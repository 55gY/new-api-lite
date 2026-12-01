package common

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJsonRawMessageToString(t *testing.T) {
	tests := []struct {
		name string
		data json.RawMessage
		want string
	}{
		{
			name: "object",
			data: json.RawMessage(`{"city":"Paris","days":0,"strict":false}`),
			want: `{"city":"Paris","days":0,"strict":false}`,
		},
		{
			name: "string",
			data: json.RawMessage(`"{\"city\":\"Paris\",\"days\":0,\"strict\":false}"`),
			want: `{"city":"Paris","days":0,"strict":false}`,
		},
		{
			name: "null",
			data: json.RawMessage(`null`),
			want: "",
		},
		{
			name: "empty",
			data: nil,
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, JsonRawMessageToString(tt.data))
		})
	}
}

func TestUnmarshalUseNumberPreservesBigIntegers(t *testing.T) {
	var parsed map[string]any
	require.NoError(t, UnmarshalUseNumber([]byte(`{"big":9007199254740993,"small":1}`), &parsed))
	data, err := Marshal(parsed)
	require.NoError(t, err)
	require.Contains(t, string(data), "9007199254740993")

	// 对照：普通 Unmarshal 把数字解成 float64，超过 2^53 的整数会丢精度。
	var lossy map[string]any
	require.NoError(t, Unmarshal([]byte(`{"big":9007199254740993}`), &lossy))
	lossyData, err := Marshal(lossy)
	require.NoError(t, err)
	require.NotContains(t, string(lossyData), "9007199254740993")
}
