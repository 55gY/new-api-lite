/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

// 独立审计日志页（D3）：只审计 token 与配置变更，剥离计费。
// 后端接口 GET /api/audit 由 B2 的审计日志基础设施提供
//（model/audit_log.go、controller/audit.go、middleware/audit.go）；
// 本页是此前缺失的前端入口：管理员查看全部审计记录。
import React, { useCallback, useEffect, useState } from 'react';
import { Button, Form, Table, Tag, Typography } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import {
  API,
  getTodayStartTimestamp,
  showError,
  timestamp2string,
} from '../../helpers';
import { ITEMS_PER_PAGE } from '../../constants';

const { Text } = Typography;

const CATEGORY_OPTIONS = [
  { label: '全部', value: '' },
  { label: '登录', value: 'login' },
  { label: '安全', value: 'security' },
  { label: '操作', value: 'operation' },
  { label: '访问令牌', value: 'access_token' },
];

const Audit = () => {
  const { t } = useTranslation();
  const [logs, setLogs] = useState([]);
  const [loading, setLoading] = useState(false);
  const [activePage, setActivePage] = useState(1);
  const [pageSize, setPageSize] = useState(ITEMS_PER_PAGE);
  const [logCount, setLogCount] = useState(0);
  const [formApi, setFormApi] = useState(null);

  const loadLogs = useCallback(
    async (page, size) => {
      setLoading(true);
      const values = formApi ? formApi.getValues() : {};
      let startTimestamp = '';
      let endTimestamp = '';
      if (values.dateRange && values.dateRange.length === 2) {
        startTimestamp = Date.parse(values.dateRange[0]) / 1000;
        endTimestamp = Date.parse(values.dateRange[1]) / 1000;
      }
      let url = `/api/audit?p=${page}&page_size=${size}`;
      if (values.category) url += `&category=${values.category}`;
      if (values.success) url += `&success=${values.success}`;
      if (values.username) url += `&username=${values.username}`;
      if (values.request_id) url += `&request_id=${values.request_id}`;
      if (startTimestamp) url += `&start_timestamp=${startTimestamp}`;
      if (endTimestamp) url += `&end_timestamp=${endTimestamp}`;
      try {
        const res = await API.get(encodeURI(url));
        const { success, message, data } = res.data;
        if (success) {
          setLogs(
            (data.items || []).map((item, idx) => ({
              ...item,
              key: item.event_id || `${item.id}-${idx}`,
            })),
          );
          setLogCount(data.total || 0);
          setActivePage(data.page || page);
          setPageSize(data.page_size || size);
        } else {
          showError(message);
        }
      } catch (e) {
        showError(e.message);
      } finally {
        setLoading(false);
      }
    },
    [formApi],
  );

  useEffect(() => {
    loadLogs(1, pageSize);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loadLogs]);

  const columns = [
    {
      title: t('时间'),
      dataIndex: 'created_at',
      render: (ts) => timestamp2string(ts),
    },
    { title: t('用户'), dataIndex: 'username' },
    { title: t('分类'), dataIndex: 'category' },
    { title: t('操作'), dataIndex: 'action' },
    {
      title: t('内容'),
      dataIndex: 'content',
      render: (text) => (
        <Text ellipsis={{ showTooltip: true }} style={{ maxWidth: 320 }}>
          {text}
        </Text>
      ),
    },
    {
      title: t('结果'),
      dataIndex: 'success',
      render: (success) =>
        success ? (
          <Tag color='green'>{t('成功')}</Tag>
        ) : (
          <Tag color='red'>{t('失败')}</Tag>
        ),
    },
    { title: 'IP', dataIndex: 'ip' },
  ];

  const now = new Date();
  return (
    <div className='mt-[60px] px-2'>
      <Form
        initValues={{
          category: '',
          success: '',
          username: '',
          request_id: '',
          dateRange: [
            timestamp2string(getTodayStartTimestamp()),
            timestamp2string(now.getTime() / 1000 + 3600),
          ],
        }}
        getFormApi={(api) => setFormApi(api)}
        onSubmit={() => loadLogs(1, pageSize)}
        layout='horizontal'
      >
        <div className='flex flex-wrap gap-2 items-end'>
          <Form.DatePicker
            field='dateRange'
            type='dateTimeRange'
            placeholder={[t('开始时间'), t('结束时间')]}
            showClear
          />
          <Form.Select field='category' placeholder={t('分类')} style={{ width: 130 }}>
            {CATEGORY_OPTIONS.map((opt) => (
              <Form.Select.Option key={opt.value} value={opt.value}>
                {t(opt.label)}
              </Form.Select.Option>
            ))}
          </Form.Select>
          <Form.Select field='success' placeholder={t('结果')} style={{ width: 110 }}>
            <Form.Select.Option value=''>{t('全部')}</Form.Select.Option>
            <Form.Select.Option value='true'>{t('成功')}</Form.Select.Option>
            <Form.Select.Option value='false'>{t('失败')}</Form.Select.Option>
          </Form.Select>
          <Form.Input field='username' placeholder={t('用户名称')} showClear />
          <Form.Input field='request_id' placeholder='Request ID' showClear />
          <Button type='primary' htmlType='submit'>
            {t('搜索')}
          </Button>
        </div>
      </Form>
      <div className='mt-2'>
        <Table
          columns={columns}
          dataSource={logs}
          loading={loading}
          pagination={{
            currentPage: activePage,
            pageSize: pageSize,
            total: logCount,
            showSizeChanger: true,
            pageSizeOptions: [10, 20, 50, 100],
            onPageSizeChange: (size) => loadLogs(1, size),
            onPageChange: (page) => loadLogs(page, pageSize),
          }}
          expandedRowRender={(record) => (
            <div style={{ lineHeight: 1.8 }}>
              <div>
                <Text strong>{t('方法')}：</Text>
                <Text>{record.method || '-'}</Text>
                <Text strong style={{ marginLeft: 16 }}>
                  {t('路由')}：
                </Text>
                <Text>{record.route || '-'}</Text>
                <Text strong style={{ marginLeft: 16 }}>
                  {t('状态码')}：
                </Text>
                <Text>{record.status || '-'}</Text>
              </div>
              <div>
                <Text strong>Request ID：</Text>
                <Text copyable>{record.request_id || '-'}</Text>
              </div>
              {record.other && (
                <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>
                  {JSON.stringify(record.other, null, 2)}
                </pre>
              )}
            </div>
          )}
          rowExpandable={(record) => Boolean(record.other || record.request_id)}
        />
      </div>
    </div>
  );
};

export default Audit;
