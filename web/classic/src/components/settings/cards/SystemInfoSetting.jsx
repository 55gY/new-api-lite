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

import React, { useContext, useState } from 'react';
import { Button, Card, Col, Form, Modal, Row, Space } from '@douyinfe/semi-ui';
import { showError, showSuccess, timestamp2string } from '../../../helpers';
import { marked } from 'marked';
import { useTranslation } from 'react-i18next';
import { StatusContext } from '../../../context/Status';
import Text from '@douyinfe/semi-ui/lib/es/typography/text';

// 系统信息（版本/检查更新/启动时间）：原其他 tab 只读分区，搬入通用 tab。
const SystemInfoSetting = () => {
  const { t } = useTranslation();
  const [checking, setChecking] = useState(false);
  const [showUpdateModal, setShowUpdateModal] = useState(false);
  const [statusState] = useContext(StatusContext);
  const [updateData, setUpdateData] = useState({
    tag_name: '',
    content: '',
  });

  const checkUpdate = async () => {
    try {
      setChecking(true);
      const res = await fetch(
        'https://api.github.com/repos/55gY/new-api-lite/releases/latest',
        {
          headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            'User-Agent': 'new-api-update-checker',
          },
        },
      ).then((response) => response.json());

      const { tag_name, body } = res;
      if (tag_name === statusState?.status?.version) {
        showSuccess(`已是最新版本：${tag_name}`);
      } else {
        setUpdateData({
          tag_name: tag_name,
          content: marked.parse(body),
        });
        setShowUpdateModal(true);
      }
    } catch (error) {
      console.error('Failed to check for updates:', error);
      showError('检查更新失败，请稍后再试');
    } finally {
      setChecking(false);
    }
  };

  const openGitHubRelease = () => {
    window.open(
      `https://github.com/55gY/new-api-lite/releases/tag/${updateData.tag_name}`,
      '_blank',
    );
  };

  const getStartTimeString = () => {
    const timestamp = statusState?.status?.start_time;
    return statusState.status ? timestamp2string(timestamp) : '';
  };

  return (
    <>
      <Form>
        <Card>
          <Form.Section text={t('系统信息')}>
            <Row>
              <Col span={16}>
                <Space>
                  <Text>
                    {t('当前版本')}：{statusState?.status?.version || t('未知')}
                  </Text>
                  <Button
                    type='primary'
                    onClick={checkUpdate}
                    loading={checking}
                  >
                    {t('检查更新')}
                  </Button>
                </Space>
              </Col>
            </Row>
            <Row>
              <Col span={16}>
                <Text>
                  {t('启动时间')}：{getStartTimeString()}
                </Text>
              </Col>
            </Row>
          </Form.Section>
        </Card>
      </Form>
      <Modal
        title={t('新版本') + '：' + updateData.tag_name}
        visible={showUpdateModal}
        onCancel={() => setShowUpdateModal(false)}
        footer={[
          <Button
            key='details'
            type='primary'
            onClick={() => {
              setShowUpdateModal(false);
              openGitHubRelease();
            }}
          >
            {t('详情')}
          </Button>,
        ]}
      >
        <div dangerouslySetInnerHTML={{ __html: updateData.content }}></div>
      </Modal>
    </>
  );
};

export default SystemInfoSetting;
