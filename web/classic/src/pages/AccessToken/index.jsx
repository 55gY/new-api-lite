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

// 命名 Access Token 管理页（B3）：列表/创建/编辑/轮换/撤销 + 旧版令牌撤销。
// 后端接口 GET/POST/PATCH/DELETE /api/user/self/access_tokens 由 B2/B3 提供
//（controller/access_token.go、model/user_access_token.go）；
// 创建/更新/删除需先过 POST /api/verify 的 300 秒会话验证（2FA 验证码），
// 未验证时后端返回 403 VERIFICATION_REQUIRED/VERIFICATION_EXPIRED，
// 本页弹出验证框，验证通过后自动重做待处理的操作。密文只在创建成功时
// 显示一次，关闭后即不可再查看。
import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Banner,
  Button,
  Card,
  Checkbox,
  Input,
  InputNumber,
  Modal,
  Table,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { API, copy, showError, showSuccess, timestamp2string } from '../../helpers';

const { Text } = Typography;

const ACCESS_TOKEN_API = '/api/user/self/access_tokens';
const VERIFY_API = '/api/verify';

const GROUP_LABELS = {
  personal: '个人',
  admin: '管理',
  system: '系统',
};

const AccessToken = () => {
  const { t } = useTranslation();
  const [tokens, setTokens] = useState([]);
  const [legacy, setLegacy] = useState(null);
  const [catalog, setCatalog] = useState([]);
  const [scopeLabels, setScopeLabels] = useState({});
  const [maxTokens, setMaxTokens] = useState(20);
  const [defaultExpiryDays, setDefaultExpiryDays] = useState(30);
  const [loading, setLoading] = useState(false);

  const [createVisible, setCreateVisible] = useState(false);
  const [createName, setCreateName] = useState('');
  const [createDays, setCreateDays] = useState(30);
  const [createScopes, setCreateScopes] = useState([]);
  const [creating, setCreating] = useState(false);

  const [editVisible, setEditVisible] = useState(false);
  const [editing, setEditing] = useState(null);
  const [editName, setEditName] = useState('');
  const [editScopes, setEditScopes] = useState([]);
  const [saving, setSaving] = useState(false);

  const [secretVisible, setSecretVisible] = useState(false);
  const [secretToken, setSecretToken] = useState('');
  const [secretName, setSecretName] = useState('');

  const [verifyVisible, setVerifyVisible] = useState(false);
  const [verifyCode, setVerifyCode] = useState('');
  const [verifying, setVerifying] = useState(false);
  const pendingAction = useRef(null);

  const loadTokens = useCallback(async () => {
    setLoading(true);
    try {
      const res = await API.get(ACCESS_TOKEN_API);
      const { success, message, data } = res.data;
      if (success) {
        setTokens((data.items || []).map((item, idx) => ({ ...item, key: item.id || idx })));
        setLegacy(data.legacy || null);
      } else {
        showError(message);
      }
    } catch (e) {
      showError(e.message);
    } finally {
      setLoading(false);
    }
  }, []);

  const loadCatalog = useCallback(async () => {
    try {
      const [catalogRes, scopesRes] = await Promise.all([
        API.get(`${ACCESS_TOKEN_API}/catalog`),
        API.get(`${ACCESS_TOKEN_API}/scopes`),
      ]);
      if (catalogRes.data?.success) {
        setCatalog(catalogRes.data.data.groups || []);
        setMaxTokens(catalogRes.data.data.max_tokens || 20);
        setDefaultExpiryDays(catalogRes.data.data.default_expiry_days || 30);
        setCreateDays(catalogRes.data.data.default_expiry_days || 30);
      }
      if (scopesRes.data?.success) {
        const labels = {};
        for (const resource of scopesRes.data.data.resources || []) {
          for (const action of resource.actions || []) {
            labels[`${resource.resource}:${action.action}`] =
              `${resource.label_key} · ${action.label_key}`;
          }
        }
        setScopeLabels(labels);
      }
    } catch (e) {
      showError(e.message);
    }
  }, []);

  useEffect(() => {
    loadTokens();
    loadCatalog();
  }, [loadTokens, loadCatalog]);

  const needsVerification = (e) => {
    const code = e?.response?.data?.code;
    return code === 'VERIFICATION_REQUIRED' || code === 'VERIFICATION_EXPIRED';
  };

  // 需安全验证的操作：403 时弹出验证框，验证通过后自动重做。
  const runWithVerification = useCallback(async (action) => {
    try {
      return await action();
    } catch (e) {
      if (needsVerification(e)) {
        pendingAction.current = action;
        setVerifyCode('');
        setVerifyVisible(true);
        return null;
      }
      throw e;
    }
  }, []);

  const doVerify = async () => {
    if (!verifyCode.trim()) {
      showError(t('请输入两步验证码'));
      return;
    }
    setVerifying(true);
    try {
      const res = await API.post(VERIFY_API, {
        method: '2fa',
        code: verifyCode.trim(),
      });
      if (res.data?.success) {
        showSuccess(t('验证成功'));
        setVerifyVisible(false);
        setVerifyCode('');
        const action = pendingAction.current;
        pendingAction.current = null;
        if (action) {
          await runWithVerification(action);
        }
      } else {
        showError(res.data?.message || t('验证失败'));
      }
    } catch (e) {
      const msg = e?.response?.data?.message || e.message;
      showError(msg);
      if (msg && msg.includes('2FA')) {
        showError(t('请先在个人设置中启用两步验证'));
      }
    } finally {
      setVerifying(false);
    }
  };

  const toggleScope = (list, setList, scope) => {
    if (list.includes(scope)) {
      setList(list.filter((s) => s !== scope));
    } else {
      setList([...list, scope]);
    }
  };

  const scopeCheckboxGroups = (selected, onToggle) => (
    <div style={{ maxHeight: 320, overflowY: 'auto' }}>
      {catalog.map((group) => (
        <div key={group.group} style={{ marginBottom: 12 }}>
          <Text strong>{t(GROUP_LABELS[group.group] || group.group)}</Text>
          {(group.resources || []).map((resource) => (
            <div key={resource.resource} style={{ marginTop: 6, marginLeft: 8 }}>
              <Text>{resource.label_key}</Text>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px 16px', marginTop: 4 }}>
                {(resource.actions || []).map((action) => {
                  const scope = `${resource.resource}:${action.action}`;
                  return (
                    <Checkbox
                      key={scope}
                      checked={selected.includes(scope)}
                      onChange={() => onToggle(scope)}
                    >
                      {action.label_key}
                    </Checkbox>
                  );
                })}
              </div>
            </div>
          ))}
        </div>
      ))}
      {catalog.length === 0 && <Text type='tertiary'>{t('权限目录加载中')}</Text>}
    </div>
  );

  const openCreate = () => {
    setCreateName('');
    setCreateDays(defaultExpiryDays);
    setCreateScopes([]);
    setCreateVisible(true);
  };

  const doCreate = async (name, scopes, days) => {
    const expiresAt = Math.floor(Date.now() / 1000) + days * 24 * 60 * 60;
    const res = await API.post(
      ACCESS_TOKEN_API,
      { name, scopes, expires_at: expiresAt },
      { skipErrorHandler: true },
    );
    const { success, message, data } = res.data;
    if (!success) {
      showError(message);
      return null;
    }
    return data;
  };

  const handleCreate = async () => {
    const name = createName.trim();
    if (!name) {
      showError(t('请输入令牌名称'));
      return;
    }
    if (createScopes.length === 0) {
      showError(t('请至少选择一个权限'));
      return;
    }
    setCreating(true);
    try {
      const data = await runWithVerification(() => doCreate(name, createScopes, createDays));
      if (!data) return;
      setCreateVisible(false);
      setSecretToken(data.token || '');
      setSecretName(data.item?.name || name);
      setSecretVisible(true);
      loadTokens();
    } catch (e) {
      showError(e?.response?.data?.message || e.message);
    } finally {
      setCreating(false);
    }
  };

  const openEdit = (record) => {
    setEditing(record);
    setEditName(record.name || '');
    setEditScopes(record.scopes || []);
    setEditVisible(true);
  };

  const handleEdit = async () => {
    if (!editing) return;
    const name = editName.trim();
    if (!name) {
      showError(t('请输入令牌名称'));
      return;
    }
    setSaving(true);
    try {
      const res = await runWithVerification(() =>
        API.patch(
          `${ACCESS_TOKEN_API}/${editing.id}`,
          { name, scopes: editScopes },
          { skipErrorHandler: true },
        ),
      );
      if (!res) return;
      const { success, message } = res.data;
      if (!success) {
        showError(message);
        return;
      }
      showSuccess(t('已保存'));
      setEditVisible(false);
      setEditing(null);
      loadTokens();
    } catch (e) {
      showError(e?.response?.data?.message || e.message);
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = (record) => {
    Modal.confirm({
      title: t('撤销令牌'),
      content: t('撤销后该令牌立即失效，此操作不可恢复，确定要撤销吗？'),
      okText: t('确定撤销'),
      cancelText: t('取消'),
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          const res = await runWithVerification(() =>
            API.delete(`${ACCESS_TOKEN_API}/${record.id}`, { skipErrorHandler: true }),
          );
          if (!res) return;
          if (res.data?.success) {
            showSuccess(t('已撤销'));
            loadTokens();
          } else {
            showError(res.data?.message);
          }
        } catch (e) {
          showError(e?.response?.data?.message || e.message);
        }
      },
    });
  };

  // 轮换：先创建同名同权限的新令牌（展示一次密文），再撤销旧令牌。
  // 创建失败时旧令牌保持不变；两次调用共用同一次 300 秒会话验证。
  const handleRotate = (record) => {
    Modal.confirm({
      title: t('轮换令牌'),
      content: t('将创建一个同名同权限的新令牌并展示一次密文，随后撤销旧令牌。确定要轮换吗？'),
      okText: t('确定轮换'),
      cancelText: t('取消'),
      onOk: async () => {
        try {
          const data = await runWithVerification(() =>
            doCreate(record.name, record.scopes || [], defaultExpiryDays),
          );
          if (!data) return;
          const res = await runWithVerification(() =>
            API.delete(`${ACCESS_TOKEN_API}/${record.id}`, { skipErrorHandler: true }),
          );
          if (res && !res.data?.success) {
            showError(res.data?.message);
            return;
          }
          setSecretToken(data.token || '');
          setSecretName(data.item?.name || record.name);
          setSecretVisible(true);
          loadTokens();
        } catch (e) {
          showError(e?.response?.data?.message || e.message);
        }
      },
    });
  };

  const handleRevokeLegacy = () => {
    Modal.confirm({
      title: t('撤销旧版令牌'),
      content: t('撤销后旧版令牌立即失效，此操作不可恢复，确定要撤销吗？'),
      okText: t('确定撤销'),
      cancelText: t('取消'),
      okButtonProps: { type: 'danger' },
      onOk: async () => {
        try {
          const res = await runWithVerification(() =>
            API.delete(`${ACCESS_TOKEN_API}/legacy`, { skipErrorHandler: true }),
          );
          if (!res) return;
          if (res.data?.success) {
            showSuccess(t('已撤销'));
            loadTokens();
          } else {
            showError(res.data?.message);
          }
        } catch (e) {
          showError(e?.response?.data?.message || e.message);
        }
      },
    });
  };

  const isExpired = (record) => record.expires_at > 0 && record.expires_at <= Date.now() / 1000;

  const columns = [
    { title: t('名称'), dataIndex: 'name' },
    {
      title: t('令牌'),
      dataIndex: 'token_hint',
      render: (hint, record) => (
        <Text code copyable={false}>
          {`nap_…${hint || ''}`}
        </Text>
      ),
    },
    {
      title: t('权限'),
      dataIndex: 'scopes',
      render: (scopes) => (
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4, maxWidth: 420 }}>
          {(scopes || []).map((scope) => (
            <Tag key={scope} size='small' color='blue'>
              {scopeLabels[scope] || scope}
            </Tag>
          ))}
          {(!scopes || scopes.length === 0) && <Text type='tertiary'>-</Text>}
        </div>
      ),
    },
    {
      title: t('过期时间'),
      dataIndex: 'expires_at',
      render: (ts, record) =>
        isExpired(record) ? (
          <Tag color='red'>{t('已过期')}</Tag>
        ) : (
          timestamp2string(ts)
        ),
    },
    {
      title: t('最后使用'),
      dataIndex: 'last_used_at',
      render: (ts) => (ts ? timestamp2string(ts) : '-'),
    },
    {
      title: t('创建时间'),
      dataIndex: 'created_at',
      render: (ts) => timestamp2string(ts),
    },
    {
      title: t('操作'),
      dataIndex: 'id',
      render: (_, record) => (
        <div style={{ display: 'flex', gap: 8 }}>
          <Button type='tertiary' size='small' onClick={() => openEdit(record)}>
            {t('编辑')}
          </Button>
          <Button type='tertiary' size='small' onClick={() => handleRotate(record)}>
            {t('轮换')}
          </Button>
          <Button type='danger' size='small' onClick={() => handleDelete(record)}>
            {t('撤销')}
          </Button>
        </div>
      ),
    },
  ];

  return (
    <div className='mt-[60px] px-2'>
      <Card
        title={t('命名令牌')}
        headerExtraContent={
          <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
            <Text type='tertiary'>
              {t('已创建')} {tokens.length}/{maxTokens}
            </Text>
            <Button
              type='primary'
              onClick={openCreate}
              disabled={tokens.length >= maxTokens}
            >
              {t('新建令牌')}
            </Button>
          </div>
        }
      >
        <Typography.Paragraph type='tertiary' style={{ marginTop: 0 }}>
          {t('命名令牌用于以受限权限调用本站 API，密文只在创建时显示一次，请立即保存。创建、编辑、轮换与撤销需先通过两步验证码（300 秒内有效）。')}
        </Typography.Paragraph>
        <Table
          columns={columns}
          dataSource={tokens}
          loading={loading}
          pagination={false}
        />
      </Card>

      {legacy && (
        <Card title={t('旧版令牌')} style={{ marginTop: 12 }}>
          <div style={{ display: 'flex', gap: 16, alignItems: 'center', flexWrap: 'wrap' }}>
            <Text>
              {t('令牌')}：<Text code>{`…${legacy.token_hint || ''}`}</Text>
            </Text>
            <Text type='tertiary'>
              {t('创建于')} {legacy.created_at ? timestamp2string(legacy.created_at) : '-'}
            </Text>
            <Text type='tertiary'>
              {t('最后使用')} {legacy.last_used_at ? timestamp2string(legacy.last_used_at) : '-'}
            </Text>
            <Button type='danger' size='small' onClick={handleRevokeLegacy}>
              {t('撤销旧版令牌')}
            </Button>
          </div>
        </Card>
      )}

      <Modal
        title={t('新建命名令牌')}
        visible={createVisible}
        onCancel={() => setCreateVisible(false)}
        onOk={handleCreate}
        okText={t('创建')}
        cancelText={t('取消')}
        confirmLoading={creating}
        width={640}
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div>
            <Text strong>{t('名称')}</Text>
            <Input
              value={createName}
              onChange={setCreateName}
              placeholder={t('1-64 个字符')}
              maxLength={64}
              style={{ marginTop: 4 }}
            />
          </div>
          <div>
            <Text strong>{t('有效期（天）')}</Text>
            <InputNumber
              value={createDays}
              onChange={setCreateDays}
              min={1}
              max={3650}
              style={{ marginTop: 4, width: 160 }}
            />
          </div>
          <div>
            <Text strong>{t('权限')}</Text>
            <div style={{ marginTop: 4 }}>
              {scopeCheckboxGroups(createScopes, (scope) =>
                toggleScope(createScopes, setCreateScopes, scope),
              )}
            </div>
          </div>
        </div>
      </Modal>

      <Modal
        title={t('编辑命名令牌')}
        visible={editVisible}
        onCancel={() => {
          setEditVisible(false);
          setEditing(null);
        }}
        onOk={handleEdit}
        okText={t('保存')}
        cancelText={t('取消')}
        confirmLoading={saving}
        width={640}
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div>
            <Text strong>{t('名称')}</Text>
            <Input
              value={editName}
              onChange={setEditName}
              maxLength={64}
              style={{ marginTop: 4 }}
            />
          </div>
          <div>
            <Text strong>{t('权限')}</Text>
            <div style={{ marginTop: 4 }}>
              {scopeCheckboxGroups(editScopes, (scope) =>
                toggleScope(editScopes, setEditScopes, scope),
              )}
            </div>
          </div>
        </div>
      </Modal>

      <Modal
        title={t('令牌密文（仅显示一次）')}
        visible={secretVisible}
        onCancel={() => {
          setSecretVisible(false);
          setSecretToken('');
        }}
        footer={
          <Button
            type='primary'
            onClick={() => {
              copy(secretToken);
              showSuccess(t('已复制'));
            }}
          >
            {t('复制令牌')}
          </Button>
        }
      >
        <Banner
          type='warning'
          closeIcon={null}
          description={t('请立即复制并妥善保存，关闭后将无法再次查看。')}
        />
        <div style={{ marginTop: 12 }}>
          <Text strong>{secretName}</Text>
          <Text code copyable style={{ display: 'block', marginTop: 8, wordBreak: 'break-all' }}>
            {secretToken}
          </Text>
        </div>
      </Modal>

      <Modal
        title={t('安全验证')}
        visible={verifyVisible}
        onCancel={() => {
          setVerifyVisible(false);
          pendingAction.current = null;
        }}
        onOk={doVerify}
        okText={t('验证')}
        cancelText={t('取消')}
        confirmLoading={verifying}
      >
        <Typography.Paragraph type='tertiary'>
          {t('该操作需先通过两步验证，验证通过后 300 秒内有效。')}
        </Typography.Paragraph>
        <Input
          value={verifyCode}
          onChange={setVerifyCode}
          placeholder={t('请输入两步验证码')}
          maxLength={6}
          onEnterPress={doVerify}
        />
      </Modal>
    </div>
  );
};

export default AccessToken;
