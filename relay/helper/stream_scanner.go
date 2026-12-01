package helper

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/55gY/new-api-lite/common"
	"github.com/55gY/new-api-lite/constant"
	"github.com/55gY/new-api-lite/logger"
	relaycommon "github.com/55gY/new-api-lite/relay/common"
	"github.com/55gY/new-api-lite/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"

	"github.com/gin-gonic/gin"
)

const (
	InitialScannerBufferSize    = 64 << 10 // 64KB (64*1024)
	DefaultMaxScannerBufferSize = 64 << 20 // 64MB (64*1024) default SSE buffer size
	DefaultPingInterval         = 10 * time.Second
)

const (
	// streamWriteTimeout bounds a write blocked on a client that stopped
	// reading so the unconditional wg.Wait() in cleanup can always finish.
	// Without it, a connected client with a full TCP buffer (no server
	// WriteTimeout) could hang the handler forever. StreamWriteBudget adds the
	// time a client reading at streamMinClientRate needs for the data.
	streamWriteTimeout  = 30 * time.Second
	streamMinClientRate = 8 << 10 // bytes per second
)

// NewStreamScanner shares relay scanner configuration. Callers buffering bounded
// task state may additionally cap a line without increasing the configured limit.
func NewStreamScanner(reader io.Reader, maxBytes ...int) *bufio.Scanner {
	limit := getScannerBufferSize()
	if len(maxBytes) > 0 && maxBytes[0] > 0 {
		limit = min(limit, maxBytes[0])
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, min(InitialScannerBufferSize, limit)), limit)
	return scanner
}

// StreamWriteBudget gives the writes of one stream a deadline of
// streamWriteTimeout past the time a client reading at streamMinClientRate
// needs for everything written so far. A fixed deadline per write cut slow
// clients off in the middle of a multi-megabyte image event, and the timeout
// looked like a client disconnect. The budget carries over between writes
// because the kernel can still hold megabytes of earlier writes and wakes a
// blocked writer only after a large part of them drains. A client that stops
// reading is still cut off once the budget runs out. Callers serialize writes.
type StreamWriteBudget struct {
	drainBy time.Time
}

// Deadline returns the write deadline for n more bytes written at now.
func (b *StreamWriteBudget) Deadline(now time.Time, n int) time.Time {
	if b.drainBy.Before(now) {
		b.drainBy = now
	}
	b.drainBy = b.drainBy.Add(time.Duration(n) * time.Second / streamMinClientRate)
	return b.drainBy.Add(streamWriteTimeout)
}

// streamResponseWriter sets the connection write deadline from its budget
// before every write. Writers that don't support deadlines (e.g. httptest
// recorders) are silently ignored.
type streamResponseWriter struct {
	gin.ResponseWriter
	budget StreamWriteBudget
}

func (w *streamResponseWriter) Write(p []byte) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(w.budget.Deadline(time.Now(), len(p)))
	return w.ResponseWriter.Write(p)
}

func (w *streamResponseWriter) WriteString(s string) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(w.budget.Deadline(time.Now(), len(s)))
	return w.ResponseWriter.WriteString(s)
}

// Unwrap lets http.ResponseController reach the connection.
func (w *streamResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func getScannerBufferSize() int {
	if constant.StreamScannerMaxBufferMB > 0 {
		return constant.StreamScannerMaxBufferMB << 20
	}
	return DefaultMaxScannerBufferSize
}

func StreamScannerHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, dataHandler func(data string, sr *StreamResult)) {
	if resp == nil || resp.Body == nil || dataHandler == nil {
		return
	}

	if info.StreamStatus == nil {
		info.StreamStatus = relaycommon.NewStreamStatus()
	}

	defer resp.Body.Close()

	streamingTimeout := time.Duration(constant.StreamingTimeout) * time.Second
	if streamingTimeout <= 0 {
		streamingTimeout = DefaultPingInterval
	}

	requestCtx := context.Background()
	if c != nil && c.Request != nil {
		requestCtx = c.Request.Context()
	}
	ctx, cancel := context.WithCancel(requestCtx)
	defer cancel()

	var (
		scanner    = NewStreamScanner(resp.Body)
		ticker     = time.NewTicker(streamingTimeout)
		pingTicker *time.Ticker
		writeMutex sync.Mutex
		wg         sync.WaitGroup
	)
	defer ticker.Stop()

	generalSettings := operation_setting.GetGeneralSetting()
	pingEnabled := generalSettings.PingIntervalEnabled && !info.DisablePing
	pingInterval := time.Duration(generalSettings.PingIntervalSeconds) * time.Second
	if pingInterval <= 0 {
		pingInterval = DefaultPingInterval
	}
	if pingEnabled {
		pingTicker = time.NewTicker(pingInterval)
		defer pingTicker.Stop()
	}

	logger.LogDebug(c, "relay timeout seconds: %d", common.RelayTimeout)
	logger.LogDebug(c, "relay max idle conns: %d", common.RelayMaxIdleConns)
	logger.LogDebug(c, "relay max idle conns per host: %d", common.RelayMaxIdleConnsPerHost)
	logger.LogDebug(c, "streaming timeout seconds: %d", int64(streamingTimeout.Seconds()))
	logger.LogDebug(c, "ping interval seconds: %d", int64(pingInterval.Seconds()))

	scanner.Split(bufio.ScanLines)
	SetEventStreamHeaders(c)

	dataChan := make(chan string, 10)
	scannerDone := make(chan struct{})
	sr := newStreamResult(info.StreamStatus)

	if pingEnabled && pingTicker != nil {
		wg.Add(1)
		gopool.Go(func() {
			defer func() {
				wg.Done()
				if r := recover(); r != nil {
					err := fmt.Errorf("ping panic: %v", r)
					logger.LogError(c, err.Error())
					info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, err)
					cancel()
				}
				logger.LogDebug(c, "ping goroutine exited")
			}()

			pingTimeout := time.NewTimer(30 * time.Minute)
			defer pingTimeout.Stop()

			for {
				select {
				case <-pingTicker.C:
					writeMutex.Lock()
					err := PingData(c)
					writeMutex.Unlock()
					if err != nil {
						logger.LogError(c, "ping data error: "+err.Error())
						info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPingFail, err)
						cancel()
						return
					}
					logger.LogDebug(c, "ping data sent")
				case <-scannerDone:
					return
				case <-ctx.Done():
					return
				case <-pingTimeout.C:
					logger.LogError(c, "ping goroutine max duration reached")
					info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPingFail, fmt.Errorf("ping max duration reached"))
					cancel()
					return
				}
			}
		})
	}

	wg.Add(1)
	gopool.Go(func() {
		defer func() {
			wg.Done()
			if r := recover(); r != nil {
				err := fmt.Errorf("data handler panic: %v", r)
				logger.LogError(c, err.Error())
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, err)
				cancel()
			}
		}()

		for {
			select {
			case <-ctx.Done():
				return
			case data, ok := <-dataChan:
				if !ok {
					return
				}
				sr.reset()
				writeMutex.Lock()
				dataHandler(data, sr)
				writeMutex.Unlock()
				if sr.IsStopped() {
					cancel()
					return
				}
			}
		}
	})

	wg.Add(1)
	gopool.Go(func() {
		defer func() {
			close(dataChan)
			close(scannerDone)
			wg.Done()
			if r := recover(); r != nil {
				err := fmt.Errorf("scanner panic: %v", r)
				logger.LogError(c, err.Error())
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, err)
				cancel()
			}
			logger.LogDebug(c, "scanner goroutine exited")
		}()

		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return
			default:
			}

			ticker.Reset(streamingTimeout)
			data := strings.TrimSpace(scanner.Text())
			logger.LogDebug(c, "stream scanner data: %s", data)

			if data == "" {
				continue
			}
			// SSE 数据行以 "data:" 开头；但部分上游会在行首直接输出裸 "[DONE]"
			//（无 "data:" 前缀），必须同样视为流结束。旧逻辑先按前缀放行再用
			// data[5:] 切片，会把裸 "[DONE]" 切成 "]" 当作正常数据转发出去。
			if strings.HasPrefix(data, "data:") {
				data = strings.TrimSpace(strings.TrimPrefix(data, "data:"))
				if data == "" {
					continue
				}
			} else if data != "[DONE]" && !strings.HasPrefix(data, "[DONE]") {
				continue
			}
			if strings.HasPrefix(data, "[DONE]") {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonDone, nil)
				logger.LogDebug(c, "received [DONE], stopping scanner")
				return
			}

			info.SetFirstResponseTime()
			info.ReceivedResponseCount++

			select {
			case dataChan <- data:
			case <-ctx.Done():
				return
			}
			continue
		}

		if err := scanner.Err(); err != nil && err != io.EOF && ctx.Err() == nil {
			logger.LogError(c, "scanner error: "+err.Error())
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonScannerErr, err)
			return
		}
		if ctx.Err() == nil {
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
		}
	})

	stopRequested := false
	select {
	case <-ticker.C:
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonTimeout, nil)
		stopRequested = true
	case <-requestCtx.Done():
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, requestCtx.Err())
		stopRequested = true
	case <-ctx.Done():
		stopRequested = true
	case <-scannerDone:
		stopRequested = ctx.Err() != nil
	}

	if stopRequested {
		cancel()
		// Closing the upstream response body unblocks a Scanner waiting in Read.
		_ = resp.Body.Close()
	}
	wg.Wait()

	// All stream goroutines have joined. Done from a successfully delivered
	// protocol completion can now correct a cancellation that won while its
	// callback was still running. Bare EOF and failed writes never qualify.
	if sr.done && info.StreamStatus.ResponseOutcome() == string(relaycommon.ResponseOutcomeCompleted) &&
		info.StreamStatus.EndReason == relaycommon.StreamEndReasonClientGone &&
		errors.Is(info.StreamStatus.EndError, context.Canceled) && !info.StreamStatus.HasErrors() {
		info.StreamStatus.EndReason = relaycommon.StreamEndReasonDone
		info.StreamStatus.EndError = nil
	}

	if info.StreamStatus.IsNormalEnd() && !info.StreamStatus.HasErrors() {
		logger.LogInfo(c, fmt.Sprintf("stream ended: %s", info.StreamStatus.Summary()))
	} else {
		logger.LogError(c, fmt.Sprintf("stream ended: %s, received=%d", info.StreamStatus.Summary(), info.ReceivedResponseCount))
	}
}
