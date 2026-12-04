import React, { useEffect, useRef, useState } from 'react';
import {
  Banner,
  Button,
  Card,
  Checkbox,
  Divider,
  Input,
  Modal,
  Spin,
  Switch,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { Download, RefreshCw, ShieldAlert, Upload } from 'lucide-react';
import { API, showError, showSuccess } from '../../helpers';
import { useTranslation } from 'react-i18next';

const BACKUP_FORMAT = 'new-api-lite.config-backup';
const BACKUP_VERSION = 1;

// 与后端 model/config_backup.go 的 configBackupCredentialKeys 保持一致。
const CONFIG_BACKUP_CREDENTIAL_KEYS = new Set([
  'SMTPServer',
  'SMTPFrom',
  'SMTPAccount',
  'SMTPToken',
  'TurnstileSiteKey',
  'TurnstileSecretKey',
  'WorkerUrl',
  'WorkerValidKey',
]);

const ConfigBackupSetting = () => {
  const { t } = useTranslation();
  const fileInputRef = useRef(null);
  const keyUploadInputRef = useRef(null);
  const [categories, setCategories] = useState([]);
  const [selectedExportCategories, setSelectedExportCategories] = useState([]);
  const [selectedRestoreCategories, setSelectedRestoreCategories] = useState([]);
  const [importedBackup, setImportedBackup] = useState(null);
  const [importedFileName, setImportedFileName] = useState('');
  const [loading, setLoading] = useState(false);
  const [gistStatus, setGistStatus] = useState(null);
  const [gistLoading, setGistLoading] = useState(false);
  const [gistBusy, setGistBusy] = useState(false);
  const [patInput, setPatInput] = useState('');

  const loadCategories = async () => {
    setLoading(true);
    try {
      const res = await API.get('/api/option/config_backup/categories');
      if (!res.data.success) {
        showError(res.data.message);
        return;
      }
      const nextCategories = res.data.data || [];
      setCategories(nextCategories);
      setSelectedExportCategories(
        nextCategories.filter((item) => !item.sensitive).map((item) => item.key),
      );
    } catch (error) {
      showError(t('加载失败'));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadCategories();
    loadGistStatus();
  }, []);

  const loadGistStatus = async () => {
    setGistLoading(true);
    try {
      const res = await API.get('/api/option/config_backup/gist/status');
      if (!res.data.success) {
        showError(res.data.message);
        return;
      }
      setGistStatus(res.data.data || null);
    } catch (error) {
      showError(t('加载 Gist 备份状态失败'));
    } finally {
      setGistLoading(false);
    }
  };

  const handleGistEnabledChange = async (checked) => {
    setGistBusy(true);
    try {
      const res = await API.put('/api/option/', {
        key: 'GistBackupEnabled',
        value: checked.toString(),
      });
      if (!res.data.success) {
        showError(res.data.message);
        return;
      }
      showSuccess(checked ? t('已启用 Gist 加密备份') : t('已停用 Gist 加密备份'));
      await loadGistStatus();
    } catch (error) {
      showError(t('更新失败'));
    } finally {
      setGistBusy(false);
    }
  };

  const handleGenerateKey = async () => {
    setGistBusy(true);
    try {
      const res = await API.post('/api/option/config_backup/gist/key/generate');
      if (!res.data.success) {
        showError(res.data.message);
        return;
      }
      showSuccess(res.data.message || t('密钥已生成'));
      await loadGistStatus();
    } catch (error) {
      showError(t('生成密钥失败'));
    } finally {
      setGistBusy(false);
    }
  };

  const handleDownloadKey = async () => {
    setGistBusy(true);
    try {
      const response = await API.get('/api/option/config_backup/gist/key/download', {
        responseType: 'blob',
      });
      const blob = new Blob([response.data], { type: 'text/plain' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = 'gist-backup.age.key';
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
      showSuccess(t('密钥文件已下载，请离机保存'));
    } catch (error) {
      showError(t('下载密钥失败'));
    } finally {
      setGistBusy(false);
    }
  };

  const handleKeyUploadClick = () => {
    keyUploadInputRef.current?.click();
  };

  const handleKeyFileChange = (event) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) {
      return;
    }
    if (file.size > 64 * 1024) {
      showError(t('密钥文件不能超过 64 KB'));
      return;
    }
    const reader = new FileReader();
    reader.onload = async () => {
      setGistBusy(true);
      try {
        const res = await API.post('/api/option/config_backup/gist/key/upload', {
          content: reader.result,
        });
        if (!res.data.success) {
          showError(res.data.message);
          return;
        }
        showSuccess(t('密钥已上传'));
        await loadGistStatus();
      } catch (error) {
        showError(t('上传密钥失败'));
      } finally {
        setGistBusy(false);
      }
    };
    reader.onerror = () => showError(t('读取密钥文件失败'));
    reader.readAsText(file);
  };

  const handleSavePAT = async () => {
    if (!patInput.trim()) {
      showError(t('请先填写 PAT'));
      return;
    }
    setGistBusy(true);
    try {
      const res = await API.post('/api/option/config_backup/gist/pat', {
        pat: patInput.trim(),
      });
      if (!res.data.success) {
        showError(res.data.message);
        return;
      }
      setPatInput('');
      showSuccess(t('PAT 已保存'));
      await loadGistStatus();
    } catch (error) {
      showError(t('保存 PAT 失败'));
    } finally {
      setGistBusy(false);
    }
  };

  const handleManualBackup = async () => {
    setGistBusy(true);
    try {
      const res = await API.post('/api/option/config_backup/gist/backup');
      if (!res.data.success) {
        showError(res.data.message);
        return;
      }
      showSuccess(t('已备份到 Gist'));
      await loadGistStatus();
    } catch (error) {
      showError(t('备份失败'));
    } finally {
      setGistBusy(false);
    }
  };

  const performGistRestore = async () => {
    setGistBusy(true);
    try {
      const res = await API.post('/api/option/config_backup/gist/restore', {
        confirm_sensitive: true,
        confirm_channels: true,
      });
      if (!res.data.success) {
        showError(res.data.message);
        return;
      }
      const data = res.data.data || {};
      const restored = data.restore || {};
      showSuccess(
        t('已从 Gist 恢复配置') +
          `：${t('设置')} ${restored.options_restored || 0}，${t('渠道')} ${restored.channels_restored || 0}`,
      );
      await loadCategories();
      await loadGistStatus();
    } catch (error) {
      showError(t('从 Gist 恢复失败'));
    } finally {
      setGistBusy(false);
    }
  };

  const handleGistRestore = () => {
    if (!gistStatus?.gist_id) {
      showError(t('尚未绑定 Gist，请先做一次备份'));
      return;
    }
    Modal.confirm({
      title: t('确认从 Gist 恢复'),
      content: [
        t('将用 Gist 上的加密备份覆盖当前配置，渠道配置会被全量替换。'),
        t('恢复前请先点“手动立即备份”，把当前实例的配置备份到 Gist。'),
        t('备份里没有用户账户与 API Token，恢复后 root 账号与 sk-token 仍需手动重建。'),
      ].join('\n'),
      okText: t('确认恢复'),
      cancelText: t('取消'),
      okButtonProps: { type: 'danger' },
      onOk: performGistRestore,
    });
  };

  const hasCategory = (selected, categoryKey) => selected.includes(categoryKey);
  const includesSensitive = (selected) =>
    categories.some((item) => item.sensitive && hasCategory(selected, item.key));
  const includesChannels = (selected) => hasCategory(selected, 'channels');

  const downloadBackup = async (includeSensitive) => {
    setLoading(true);
    try {
      const response = await API.post(
        '/api/option/config_backup/export',
        {
          categories: selectedExportCategories,
          include_sensitive: includeSensitive,
        },
        { responseType: 'blob' },
      );
      const blob = new Blob([response.data], { type: 'application/json' });
      const contentDisposition = response.headers?.['content-disposition'] || '';
      const matchedName = contentDisposition.match(/filename=([^;]+)/i);
      const filename = matchedName
        ? matchedName[1].replace(/"/g, '')
        : `new-api-lite-config-backup-${new Date().toISOString().replace(/[:.]/g, '-')}.json`;
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
      showSuccess(t('配置备份已下载'));
    } catch (error) {
      showError(t('导出配置失败'));
    } finally {
      setLoading(false);
    }
  };

  const handleExport = () => {
    if (selectedExportCategories.length === 0) {
      showError(t('请至少选择一个配置类别'));
      return;
    }
    const sensitive = includesSensitive(selectedExportCategories);
    if (!sensitive) {
      downloadBackup(false);
      return;
    }
    Modal.confirm({
      title: t('导出敏感配置'),
      content: t(
        '所选内容包含渠道密钥或系统凭据。导出的 JSON 将包含明文敏感信息，请仅保存到受信任且受保护的位置。是否继续？',
      ),
      okText: t('确认导出'),
      cancelText: t('取消'),
      okButtonProps: { type: 'danger' },
      onOk: () => downloadBackup(true),
    });
  };

  const handleImportClick = () => {
    fileInputRef.current?.click();
  };

  const handleFileChange = (event) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) {
      return;
    }
    if (file.size > 16 * 1024 * 1024) {
      showError(t('备份文件不能超过 16 MB'));
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      try {
        const backup = JSON.parse(reader.result);
        if (
          backup?.format !== BACKUP_FORMAT ||
          backup?.version !== BACKUP_VERSION ||
          !Array.isArray(backup?.categories)
        ) {
          showError(t('不是受支持的配置备份文件'));
          return;
        }
        setImportedBackup(backup);
        setImportedFileName(file.name);
        setSelectedRestoreCategories(backup.categories);
        showSuccess(t('备份文件已载入，请选择需要还原的类别'));
      } catch (error) {
        showError(t('无法解析配置备份文件'));
      }
    };
    reader.onerror = () => showError(t('读取配置备份文件失败'));
    reader.readAsText(file);
  };

  const performRestore = async () => {
    setLoading(true);
    try {
      const res = await API.post('/api/option/config_backup/restore', {
        backup: importedBackup,
        categories: selectedRestoreCategories,
        confirm_sensitive: includesSensitive(selectedRestoreCategories),
        confirm_channels: includesChannels(selectedRestoreCategories),
      });
      if (!res.data.success) {
        showError(res.data.message);
        return;
      }
      const data = res.data.data || {};
      showSuccess(
        t('配置还原成功') +
          `：${t('设置')} ${data.options_restored || 0}，${t('渠道')} ${data.channels_restored || 0}`,
      );
      setImportedBackup(null);
      setImportedFileName('');
      setSelectedRestoreCategories([]);
      await loadCategories();
    } catch (error) {
      showError(t('还原配置失败'));
    } finally {
      setLoading(false);
    }
  };

  const handleRestore = () => {
    if (!importedBackup) {
      showError(t('请先导入配置备份文件'));
      return;
    }
    if (selectedRestoreCategories.length === 0) {
      showError(t('请至少选择一个配置类别'));
      return;
    }
    const includesSensitiveData = includesSensitive(selectedRestoreCategories);
    const replacesChannels = includesChannels(selectedRestoreCategories);
    const notices = [t('仅会还原当前勾选的类别，未勾选的当前配置保持不变。')];
    if (includesSensitiveData) {
      notices.push(t('将覆盖当前 SMTP、Turnstile、Worker 凭据或渠道密钥。'));
    }
    if (replacesChannels) {
      notices.push(t('将替换当前全部渠道和模型能力配置，建议先下载当前备份。'));
    }
    Modal.confirm({
      title: t('确认还原配置'),
      content: notices.join('\n'),
      okText: t('确认还原'),
      cancelText: t('取消'),
      okButtonProps: { type: 'danger' },
      onOk: performRestore,
    });
  };

  // 与后端 model/config_backup.go 的 configBackupOptionCategory 保持一致，
  // 把备份文件里的 options 键归到所属分类。
  const getBackupOptionCategory = (key) => {
    if (CONFIG_BACKUP_CREDENTIAL_KEYS.has(key)) {
      return 'credentials';
    }
    if (
      key.startsWith('global.') ||
      key.startsWith('claude.') ||
      key.startsWith('gemini.') ||
      key.startsWith('qwen.')
    ) {
      return 'model';
    }
    if (key.startsWith('console_setting.')) {
      return 'console';
    }
    if (
      key.startsWith('performance_setting.') ||
      key.startsWith('perf_metrics_setting.') ||
      key === 'StreamCacheQueueLength'
    ) {
      return 'performance';
    }
    if (key.startsWith('fetch_setting.') || key.startsWith('legal.')) {
      return 'security';
    }
    if (
      key.startsWith('general_setting.') ||
      key.startsWith('monitor_setting.') ||
      key.startsWith('token_setting.') ||
      key.startsWith('channel_affinity_setting.') ||
      key.startsWith('Automatic') ||
      key === 'ChannelDisableThreshold' ||
      key === 'RetryTimes' ||
      key === 'UserUsableGroups' ||
      key === 'CheckSensitiveEnabled' ||
      key === 'CheckSensitiveOnPromptEnabled' ||
      key === 'StopOnSensitiveEnabled' ||
      key === 'SensitiveWords'
    ) {
      return 'operation';
    }
    return 'system';
  };

  // 按上传备份文件内容计算各分类数量（口径与后端 ConfigBackupCategories
  // 的 item_count 一致：目录=供应商数+模型数，渠道=渠道数，其余分类=options 键数）。
  const countBackupCategories = (backup) => {
    const counts = {};
    for (const key of Object.keys(backup?.options || {})) {
      const category = getBackupOptionCategory(key);
      counts[category] = (counts[category] || 0) + 1;
    }
    counts.catalog =
      (backup?.catalog?.vendors?.length || 0) +
      (backup?.catalog?.models?.length || 0);
    counts.channels = backup?.channels?.channels?.length || 0;
    return counts;
  };

  const renderCategories = (selected, setSelected, availableKeys, itemCounts) => (
    <Checkbox.Group value={selected} onChange={setSelected}>
      <div className='grid grid-cols-1 gap-3 md:grid-cols-2'>
        {categories
          .filter((item) => !availableKeys || availableKeys.includes(item.key))
          .map((item) => (
            <Card key={item.key} className='!border-gray-200'>
              <Checkbox value={item.key}>
                <div className='flex flex-wrap items-center gap-2'>
                  <Typography.Text strong>{t(item.name)}</Typography.Text>
                  {item.sensitive && <Tag color='red'>{t('敏感信息')}</Tag>}
                  {item.destructive && <Tag color='orange'>{t('覆盖现有渠道')}</Tag>}
                  <Tag color='blue'>
                    {itemCounts ? (itemCounts[item.key] ?? 0) : item.item_count}
                  </Tag>
                </div>
                <Typography.Paragraph className='!mb-0 !mt-2 !text-xs !text-gray-500'>
                  {t(item.description)}
                </Typography.Paragraph>
              </Checkbox>
            </Card>
          ))}
      </div>
    </Checkbox.Group>
  );

  return (
    <Spin spinning={loading} size='large'>
      <Card title={t('配置备份与还原')} style={{ marginTop: '10px' }}>
        <Banner
          type='info'
          closeIcon={null}
          description={t(
            '备份仅包含当前有效的系统配置与可选渠道配置；不会包含用户账户、API Token、2FA、请求日志、tokens 使用统计、性能指标或 SQLite 数据库文件。',
          )}
        />
        <div className='mt-5'>
          <Typography.Title heading={5}>{t('导出配置备份')}</Typography.Title>
          <Typography.Paragraph className='!text-gray-500'>
            {t('选择需要保存的配置类别。敏感凭据和渠道密钥默认不选择，并会在下载前要求确认。')}
          </Typography.Paragraph>
          {renderCategories(selectedExportCategories, setSelectedExportCategories)}
          <div className='mt-4 flex flex-wrap gap-3'>
            <Button icon={<Download size={16} />} type='primary' onClick={handleExport}>
              {t('下载配置备份')}
            </Button>
            <Button icon={<RefreshCw size={16} />} theme='borderless' onClick={loadCategories}>
              {t('刷新类别')}
            </Button>
          </div>
        </div>

        <Divider margin='24px' />

        <div>
          <Typography.Title heading={5}>{t('导入并还原配置')}</Typography.Title>
          <Typography.Paragraph className='!text-gray-500'>
            {t('选择本系统导出的 JSON 备份文件。载入后可再次选择本次需要还原的类别。')}
          </Typography.Paragraph>
          <input
            ref={fileInputRef}
            type='file'
            accept='application/json,.json'
            onChange={handleFileChange}
            style={{ display: 'none' }}
          />
          <Button icon={<Upload size={16} />} onClick={handleImportClick}>
            {t('选择备份文件')}
          </Button>
          {importedBackup && (
            <div className='mt-4'>
              <Banner
                type='warning'
                closeIcon={null}
                icon={<ShieldAlert size={18} />}
                description={`${t('已载入')} ${importedFileName} · ${t('创建时间')} ${new Date(importedBackup.created_at).toLocaleString()}`}
              />
              <div className='mt-4'>
                {renderCategories(
                  selectedRestoreCategories,
                  setSelectedRestoreCategories,
                  importedBackup.categories,
                  countBackupCategories(importedBackup),
                )}
              </div>
              <Button className='mt-4' type='danger' onClick={handleRestore}>
                {t('还原所选配置')}
              </Button>
            </div>
          )}
        </div>

        <Divider margin='24px' />

        <div>
          <Typography.Title heading={5}>{t('Gist 加密备份')}</Typography.Title>
          <Typography.Paragraph className='!text-gray-500'>
            {t(
              '保存配置后自动把加密后的全量配置备份推送到一个 secret Gist；密钥与 PAT 只存在服务器本地文件里。',
            )}
          </Typography.Paragraph>
          <Banner
            type='warning'
            closeIcon={null}
            icon={<ShieldAlert size={18} />}
            description={t(
              '密钥丢失不可恢复：服务器重装且手里那份密钥副本也丢失时，Gist 上的密文永远解不开。生成密钥后请立即下载并离机保存至少两份。备份里没有用户账户与 API Token（tokens/users），恢复后 root 账号与 sk-token 仍需手动重建。恢复前请先手动备份当前实例，渠道还原是全量替换。',
            )}
          />
          {gistStatus && !gistStatus.key_exists && (
            <div className='mt-4'>
              <Banner
                type='warning'
                closeIcon={null}
                description={t('尚未生成密钥：请先生成或上传密钥文件，再启用自动备份。')}
              />
            </div>
          )}
          <div className='mt-4 flex flex-wrap items-center gap-3'>
            <Typography.Text strong>{t('自动备份')}</Typography.Text>
            <Switch
              checked={!!gistStatus?.enabled}
              onChange={handleGistEnabledChange}
              disabled={gistBusy || gistLoading}
            />
            <Typography.Text className='!text-gray-500'>
              {gistStatus?.enabled ? t('已启用') : t('未启用')}
            </Typography.Text>
            <Button
              icon={<RefreshCw size={16} />}
              theme='borderless'
              onClick={loadGistStatus}
              disabled={gistLoading}
            >
              {t('刷新状态')}
            </Button>
          </div>

          <div className='mt-4 grid grid-cols-1 gap-3 md:grid-cols-2'>
            <Card className='!border-gray-200'>
              <Typography.Text strong>{t('密钥状态')}</Typography.Text>
              <Typography.Paragraph className='!mb-2 !mt-2 !text-xs !text-gray-500'>
                {gistStatus?.key_exists
                  ? `${t('已存在')} · ${gistStatus.key_public_key || ''}`
                  : t('未生成或未上传')}
                {gistStatus?.key_fingerprint
                  ? ` · ${t('指纹')} ${gistStatus.key_fingerprint.slice(0, 16)}…`
                  : ''}
              </Typography.Paragraph>
              <div className='flex flex-wrap gap-2'>
                <Button onClick={handleGenerateKey} disabled={gistBusy}>
                  {t('生成密钥')}
                </Button>
                <Button
                  icon={<Download size={16} />}
                  onClick={handleDownloadKey}
                  disabled={gistBusy || !gistStatus?.key_exists}
                >
                  {t('下载密钥')}
                </Button>
                <Button
                  icon={<Upload size={16} />}
                  onClick={handleKeyUploadClick}
                  disabled={gistBusy}
                >
                  {t('上传密钥')}
                </Button>
                <input
                  ref={keyUploadInputRef}
                  type='file'
                  accept='.key,text/plain'
                  onChange={handleKeyFileChange}
                  style={{ display: 'none' }}
                />
              </div>
            </Card>

            <Card className='!border-gray-200'>
              <Typography.Text strong>{t('GitHub PAT')}</Typography.Text>
              <Typography.Paragraph className='!mb-2 !mt-2 !text-xs !text-gray-500'>
                {gistStatus?.pat_configured
                  ? t('已设置（只显示是否已设置，不回显 PAT）')
                  : t('未设置：请用细粒度 PAT，仅 Gists Read and write，Repository access 选 No access，并设有效期')}
              </Typography.Paragraph>
              <div className='flex flex-wrap gap-2'>
                <Input
                  type='password'
                  value={patInput}
                  onChange={setPatInput}
                  placeholder={t('粘贴 GitHub 细粒度 PAT')}
                  style={{ flex: 1, minWidth: 180 }}
                />
                <Button type='primary' onClick={handleSavePAT} disabled={gistBusy}>
                  {t('保存 PAT')}
                </Button>
              </div>
            </Card>
          </div>

          <div className='mt-4'>
            <Typography.Paragraph className='!mb-2 !text-xs !text-gray-500'>
              {`${t('Gist ID')}：${gistStatus?.gist_id || t('尚未创建')} · ${t('上次成功备份')}：${
                gistStatus?.last_success_at
                  ? new Date(gistStatus.last_success_at).toLocaleString()
                  : t('无')
              } · ${t('最近结果')}：${gistStatus?.last_status || t('无')}`}
            </Typography.Paragraph>
            <div className='flex flex-wrap gap-3'>
              <Button type='primary' onClick={handleManualBackup} disabled={gistBusy}>
                {t('手动立即备份')}
              </Button>
              <Button
                type='danger'
                icon={<ShieldAlert size={16} />}
                onClick={handleGistRestore}
                disabled={gistBusy || !gistStatus?.gist_id}
              >
                {t('从 Gist 恢复')}
              </Button>
            </div>
          </div>
        </div>
      </Card>
    </Spin>
  );
};

export default ConfigBackupSetting;
