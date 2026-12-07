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

import React, { useContext, useEffect, useState } from 'react';
import { Card, Typography } from '@douyinfe/semi-ui';
import {
  API,
  copy,
  showError,
  showInfo,
  showSuccess,
  setStatusData,
  setUserData,
} from '../../helpers';
import { UserContext } from '../../context/User';
import { useTranslation } from 'react-i18next';
import AccountManagement from './account/AccountManagement';
import ChangePasswordModal from './account/ChangePasswordModal';

// 账户 tab：用户信息摘要（只读）+ 系统访问令牌 + 修改密码 + 2FA。
// 状态逻辑迁自原个人页 PersonalSetting，接口不变。
const AccountSetting = () => {
  const [userState, userDispatch] = useContext(UserContext);
  const { t } = useTranslation();

  const [inputs, setInputs] = useState({
    original_password: '',
    set_new_password: '',
    set_new_password_confirmation: '',
  });
  const [showChangePasswordModal, setShowChangePasswordModal] = useState(false);
  const [turnstileEnabled, setTurnstileEnabled] = useState(false);
  const [turnstileSiteKey, setTurnstileSiteKey] = useState('');
  const [turnstileToken, setTurnstileToken] = useState('');
  const [systemToken, setSystemToken] = useState('');

  useEffect(() => {
    const saved = localStorage.getItem('status');
    if (saved) {
      const parsed = JSON.parse(saved);
      if (parsed.turnstile_check) {
        setTurnstileEnabled(true);
        setTurnstileSiteKey(parsed.turnstile_site_key);
      }
    }
    (async () => {
      try {
        const res = await API.get('/api/status');
        const { success, data } = res.data;
        if (success && data) {
          setStatusData(data);
          if (data.turnstile_check) {
            setTurnstileEnabled(true);
            setTurnstileSiteKey(data.turnstile_site_key);
          } else {
            setTurnstileEnabled(false);
            setTurnstileSiteKey('');
          }
        }
      } catch (e) {
        // Ignore status refresh failures and keep the default Turnstile state.
      }
    })();

    getUserData();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleInputChange = (name, value) => {
    setInputs((prev) => ({ ...prev, [name]: value }));
  };

  const getUserData = async () => {
    const res = await API.get('/api/user/self');
    const { success, message, data } = res.data;
    if (success) {
      userDispatch({ type: 'login', payload: data });
      setUserData(data);
    } else {
      showError(message);
    }
  };

  const generateAccessToken = async () => {
    const res = await API.get('/api/user/token');
    const { success, message, data } = res.data;
    if (success) {
      setSystemToken(data);
      await copy(data);
      showSuccess(t('令牌已重置并已复制到剪贴板'));
    } else {
      showError(message);
    }
  };

  const handleSystemTokenClick = async (e) => {
    e.target.select();
    await copy(e.target.value);
    showSuccess(t('系统令牌已复制到剪切板'));
  };

  const changePassword = async () => {
    if (turnstileEnabled && turnstileToken === '') {
      showInfo(t('请稍后几秒重试，Turnstile 正在检查用户环境！'));
      return;
    }
    if (inputs.set_new_password === '') {
      showError(t('请输入新密码！'));
      return;
    }
    if (inputs.original_password === inputs.set_new_password) {
      showError(t('新密码需要和原密码不一致！'));
      return;
    }
    if (inputs.set_new_password !== inputs.set_new_password_confirmation) {
      showError(t('两次输入的密码不一致！'));
      return;
    }
    const res = await API.put('/api/user/self', {
      original_password: inputs.original_password,
      password: inputs.set_new_password,
    });
    const { success, message } = res.data;
    if (success) {
      showSuccess(t('密码修改成功！'));
    } else {
      showError(message);
    }
    setShowChangePasswordModal(false);
  };

  return (
    <div
      style={{
        display: 'flex',
        flexDirection: 'column',
        gap: '10px',
        marginTop: '10px',
      }}
    >
      <Card className='!rounded-2xl'>
        <Typography.Text className='text-lg font-medium'>
          {t('用户信息')}
        </Typography.Text>
        <div className='flex flex-wrap gap-x-8 gap-y-2 mt-3'>
          <Typography.Text type='tertiary'>
            {t('用户名')}：{userState?.user?.username || ''}
          </Typography.Text>
          <Typography.Text type='tertiary'>
            ID：{userState?.user?.id ?? ''}
          </Typography.Text>
          <Typography.Text type='tertiary'>
            {t('请求次数')}：{userState?.user?.request_count || 0}
          </Typography.Text>
        </div>
      </Card>

      <AccountManagement
        t={t}
        systemToken={systemToken}
        generateAccessToken={generateAccessToken}
        handleSystemTokenClick={handleSystemTokenClick}
        setShowChangePasswordModal={setShowChangePasswordModal}
      />

      <ChangePasswordModal
        t={t}
        showChangePasswordModal={showChangePasswordModal}
        setShowChangePasswordModal={setShowChangePasswordModal}
        inputs={inputs}
        handleInputChange={handleInputChange}
        changePassword={changePassword}
        turnstileEnabled={turnstileEnabled}
        turnstileSiteKey={turnstileSiteKey}
        setTurnstileToken={setTurnstileToken}
      />
    </div>
  );
};

export default AccountSetting;
