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

import React, { useContext, useEffect, useRef, useState } from 'react';
import { Button, Card, Form, Radio, Toast } from '@douyinfe/semi-ui';
import { IconMail, IconKey, IconBell, IconLink } from '@douyinfe/semi-icons';
import { useTranslation } from 'react-i18next';
import { showError, showSuccess } from '../../../helpers';
import CodeViewer from '../../playground/CodeViewer';
import { UserContext } from '../../../context/User';
import { fetchUserSetting, saveUserSettingMerged } from '../userSetting';

// 通知接收方式（原个人页通知 tab 的 10 字段）：搬入通知 tab 后保存路径
// 不变（PUT /api/user/setting），但保存前取当前 setting 全量合并，
// 只替换通知字段，record_ip_log 原样带回，防与日志 tab 互清。
const NotificationReceiveSetting = () => {
  const { t } = useTranslation();
  const formApiRef = useRef(null);
  const [userState] = useContext(UserContext);
  const isAdminOrRoot = (userState?.user?.role || 0) >= 10;
  const [notificationSettings, setNotificationSettings] = useState({
    warningType: 'email',
    webhookUrl: '',
    webhookSecret: '',
    notificationEmail: '',
    barkUrl: '',
    gotifyUrl: '',
    gotifyToken: '',
    gotifyPriority: 5,
    upstreamModelUpdateNotifyEnabled: false,
  });

  useEffect(() => {
    (async () => {
      try {
        const settings = await fetchUserSetting();
        setNotificationSettings({
          warningType: settings.notify_type || 'email',
          webhookUrl: settings.webhook_url || '',
          webhookSecret: settings.webhook_secret || '',
          notificationEmail: settings.notification_email || '',
          barkUrl: settings.bark_url || '',
          gotifyUrl: settings.gotify_url || '',
          gotifyToken: settings.gotify_token || '',
          gotifyPriority:
            settings.gotify_priority !== undefined
              ? settings.gotify_priority
              : 5,
          upstreamModelUpdateNotifyEnabled:
            settings.upstream_model_update_notify_enabled === true,
        });
      } catch (e) {
        showError(t('设置保存失败'));
      }
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (formApiRef.current) {
      formApiRef.current.setValues(notificationSettings);
    }
  }, [notificationSettings]);

  const handleFormChange = (field, value) => {
    setNotificationSettings((prev) => ({
      ...prev,
      [field]: value?.target
        ? value.target.value !== undefined
          ? value.target.value
          : value.target.checked
        : value,
    }));
  };

  const saveNotificationSettings = async () => {
    try {
      const res = await saveUserSettingMerged({
        notify_type: notificationSettings.warningType,
        webhook_url: notificationSettings.webhookUrl,
        webhook_secret: notificationSettings.webhookSecret,
        notification_email: notificationSettings.notificationEmail,
        bark_url: notificationSettings.barkUrl,
        gotify_url: notificationSettings.gotifyUrl,
        gotify_token: notificationSettings.gotifyToken,
        gotify_priority: (() => {
          const parsed = parseInt(notificationSettings.gotifyPriority);
          return isNaN(parsed) ? 5 : parsed;
        })(),
        upstream_model_update_notify_enabled:
          notificationSettings.upstreamModelUpdateNotifyEnabled === true,
      });
      if (res.data.success) {
        showSuccess(t('设置保存成功'));
      } else {
        showError(res.data.message);
      }
    } catch (error) {
      showError(t('设置保存失败'));
    }
  };

  const handleSubmit = () => {
    if (formApiRef.current) {
      formApiRef.current
        .validate()
        .then(() => {
          saveNotificationSettings();
        })
        .catch((errors) => {
          console.log('表单验证失败:', errors);
          Toast.error(t('请检查表单填写是否正确'));
        });
    } else {
      saveNotificationSettings();
    }
  };

  return (
    <Card>
      <Form
        getFormApi={(api) => (formApiRef.current = api)}
        initValues={notificationSettings}
        onSubmit={handleSubmit}
      >
        <Form.Section text={t('通知接收方式')}>
          <Form.RadioGroup
            field='warningType'
            label={t('通知方式')}
            initValue={notificationSettings.warningType}
            onChange={(value) => handleFormChange('warningType', value)}
            rules={[{ required: true, message: t('请选择通知方式') }]}
          >
            <Radio value='email'>{t('邮件通知')}</Radio>
            <Radio value='webhook'>{t('Webhook通知')}</Radio>
            <Radio value='bark'>{t('Bark通知')}</Radio>
            <Radio value='gotify'>{t('Gotify通知')}</Radio>
          </Form.RadioGroup>

          {isAdminOrRoot && (
            <Form.Switch
              field='upstreamModelUpdateNotifyEnabled'
              label={t('接收上游模型更新通知')}
              checkedText={t('开')}
              uncheckedText={t('关')}
              onChange={(value) =>
                handleFormChange('upstreamModelUpdateNotifyEnabled', value)
              }
              extraText={t(
                '仅管理员可用。开启后，当系统定时检测全部渠道发现上游模型变更或检测异常时，将按你选择的通知方式发送汇总通知；渠道或模型过多时会自动省略部分明细。',
              )}
            />
          )}

          {/* 邮件通知设置 */}
          {notificationSettings.warningType === 'email' && (
            <Form.Input
              field='notificationEmail'
              label={t('通知邮箱')}
              placeholder={t('留空则使用账号绑定的邮箱')}
              onChange={(val) =>
                handleFormChange('notificationEmail', val)
              }
              prefix={<IconMail />}
              extraText={t(
                '设置用于接收通知的邮箱地址，不填则使用账号绑定的邮箱',
              )}
              showClear
            />
          )}

          {/* Webhook通知设置 */}
          {notificationSettings.warningType === 'webhook' && (
            <>
              <Form.Input
                field='webhookUrl'
                label={t('Webhook地址')}
                placeholder={t(
                  '请输入Webhook地址，例如: https://example.com/webhook',
                )}
                onChange={(val) => handleFormChange('webhookUrl', val)}
                prefix={<IconLink />}
                extraText={t(
                  '只支持HTTPS，系统将以POST方式发送通知，请确保地址可以接收POST请求',
                )}
                showClear
                rules={[
                  {
                    required:
                      notificationSettings.warningType === 'webhook',
                    message: t('请输入Webhook地址'),
                  },
                  {
                    pattern: /^https:\/\/.+/,
                    message: t('Webhook地址必须以https://开头'),
                  },
                ]}
              />

              <Form.Input
                field='webhookSecret'
                label={t('接口凭证')}
                placeholder={t('请输入密钥')}
                onChange={(val) => handleFormChange('webhookSecret', val)}
                prefix={<IconKey />}
                extraText={t(
                  '密钥将以Bearer方式添加到请求头中，用于验证webhook请求的合法性',
                )}
                showClear
              />

              <Form.Slot label={t('Webhook请求结构说明')}>
                <div>
                  <div style={{ height: '200px', marginBottom: '12px' }}>
                    <CodeViewer
                      content={{
                        type: 'notification',
                        title: '系统通知',
                        content: '您有一条新的系统通知',
                        values: [],
                        timestamp: 1739950503,
                      }}
                      title='webhook'
                      language='json'
                    />
                  </div>
                  <div className='text-xs text-gray-500 leading-relaxed'>
                    <div>
                      <strong>type:</strong>{' '}
                      {t('通知类型')}{' '}
                    </div>
                    <div>
                      <strong>title:</strong> {t('通知标题')}
                    </div>
                    <div>
                      <strong>content:</strong>{' '}
                      {t('通知内容')}
                    </div>
                    <div>
                      <strong>values:</strong>{' '}
                      {t('按顺序替换content中的变量占位符')}
                    </div>
                    <div>
                      <strong>timestamp:</strong> {t('Unix时间戳')}
                    </div>
                  </div>
                </div>
              </Form.Slot>
            </>
          )}

          {/* Bark推送设置 */}
          {notificationSettings.warningType === 'bark' && (
            <>
              <Form.Input
                field='barkUrl'
                label={t('Bark推送URL')}
                placeholder={t(
                  '请输入Bark推送URL，例如: https://api.day.app/yourkey/{{title}}/{{content}}',
                )}
                onChange={(val) => handleFormChange('barkUrl', val)}
                prefix={<IconLink />}
                extraText={t(
                  '支持HTTP和HTTPS，模板变量: {{title}} (通知标题), {{content}} (通知内容)',
                )}
                showClear
                rules={[
                  {
                    required: notificationSettings.warningType === 'bark',
                    message: t('请输入Bark推送URL'),
                  },
                  {
                    pattern: /^https?:\/\/.+/,
                    message: t('Bark推送URL必须以http://或https://开头'),
                  },
                ]}
              />

              <div className='mt-3 p-4 bg-gray-50/50 rounded-xl'>
                <div className='text-sm text-gray-700 mb-3'>
                  <strong>{t('模板示例')}</strong>
                </div>
                <div className='text-xs text-gray-600 font-mono bg-white p-3 rounded-lg shadow-sm mb-4'>
                  https://api.day.app/yourkey/{'{{title}}'}/
                  {'{{content}}'}?sound=alarm&group=notification
                </div>
                <div className='text-xs text-gray-500 space-y-2'>
                  <div>
                    • <strong>{'title'}:</strong> {t('通知标题')}
                  </div>
                  <div>
                    • <strong>{'content'}:</strong> {t('通知内容')}
                  </div>
                  <div className='mt-3 pt-3 border-t border-gray-200'>
                    <span className='text-gray-400'>
                      {t('更多参数请参考')}
                    </span>{' '}
                    <a
                      href='https://github.com/Finb/Bark'
                      target='_blank'
                      rel='noopener noreferrer'
                      className='text-blue-500 hover:text-blue-600 font-medium'
                    >
                      Bark {t('官方文档')}
                    </a>
                  </div>
                </div>
              </div>
            </>
          )}

          {/* Gotify推送设置 */}
          {notificationSettings.warningType === 'gotify' && (
            <>
              <Form.Input
                field='gotifyUrl'
                label={t('Gotify服务器地址')}
                placeholder={t(
                  '请输入Gotify服务器地址，例如: https://gotify.example.com',
                )}
                onChange={(val) => handleFormChange('gotifyUrl', val)}
                prefix={<IconLink />}
                extraText={t(
                  '支持HTTP和HTTPS，填写Gotify服务器的完整URL地址',
                )}
                showClear
                rules={[
                  {
                    required:
                      notificationSettings.warningType === 'gotify',
                    message: t('请输入Gotify服务器地址'),
                  },
                  {
                    pattern: /^https?:\/\/.+/,
                    message: t(
                      'Gotify服务器地址必须以http://或https://开头',
                    ),
                  },
                ]}
              />

              <Form.Input
                field='gotifyToken'
                label={t('Gotify应用令牌')}
                placeholder={t('请输入Gotify应用令牌')}
                onChange={(val) => handleFormChange('gotifyToken', val)}
                prefix={<IconKey />}
                extraText={t(
                  '在Gotify服务器创建应用后获得的令牌，用于发送通知',
                )}
                showClear
                rules={[
                  {
                    required:
                      notificationSettings.warningType === 'gotify',
                    message: t('请输入Gotify应用令牌'),
                  },
                ]}
              />

              <Form.AutoComplete
                field='gotifyPriority'
                label={t('消息优先级')}
                placeholder={t('请选择消息优先级')}
                data={[
                  { value: 0, label: t('0 - 最低') },
                  { value: 2, label: t('2 - 低') },
                  { value: 5, label: t('5 - 正常（默认）') },
                  { value: 8, label: t('8 - 高') },
                  { value: 10, label: t('10 - 最高') },
                ]}
                onChange={(val) =>
                  handleFormChange('gotifyPriority', val)
                }
                prefix={<IconBell />}
                extraText={t('消息优先级，范围0-10，默认为5')}
                style={{ width: '100%', maxWidth: '300px' }}
              />

              <div className='mt-3 p-4 bg-gray-50/50 rounded-xl'>
                <div className='text-sm text-gray-700 mb-3'>
                  <strong>{t('配置说明')}</strong>
                </div>
                <div className='text-xs text-gray-500 space-y-2'>
                  <div>
                    1. {t('在Gotify服务器的应用管理中创建新应用')}
                  </div>
                  <div>
                    2.{' '}
                    {t(
                      '复制应用的令牌（Token）并填写到上方的应用令牌字段',
                    )}
                  </div>
                  <div>3. {t('填写Gotify服务器的完整URL地址')}</div>
                  <div className='mt-3 pt-3 border-t border-gray-200'>
                    <span className='text-gray-400'>
                      {t('更多信息请参考')}
                    </span>{' '}
                    <a
                      href='https://gotify.net/'
                      target='_blank'
                      rel='noopener noreferrer'
                      className='text-blue-500 hover:text-blue-600 font-medium'
                    >
                      Gotify {t('官方文档')}
                    </a>
                  </div>
                </div>
              </div>
            </>
          )}


          <Button type='primary' onClick={handleSubmit}>
            {t('保存设置')}
          </Button>
        </Form.Section>
      </Form>
    </Card>
  );
};

export default NotificationReceiveSetting;
