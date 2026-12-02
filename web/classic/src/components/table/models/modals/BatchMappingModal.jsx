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

// 模型批量设置映射 Modal：原样搬自 web/classic/src/pages/Models/index.jsx。

import React from 'react';
import { Banner, Input, Modal } from '@douyinfe/semi-ui';
import { IconInfoCircle } from '@douyinfe/semi-icons';

const BatchMappingModal = ({
  t,
  batchMappingModalVisible,
  setBatchMappingModalVisible,
  setRequestModelForAllChannelsForBatch,
  batchSettingMapping,
  batchMappingRequestModel,
  setBatchMappingRequestModel,
  batchMappingAffectedInfo,
}) => {
  return (
    <Modal
      title={t('批量设置模型映射')}
      visible={batchMappingModalVisible}
      onCancel={() => setBatchMappingModalVisible(false)}
      onOk={setRequestModelForAllChannelsForBatch}
      okText={t('确定')}
      cancelText={t('取消')}
      okButtonProps={{ loading: batchSettingMapping, disabled: !batchMappingRequestModel.trim() }}
    >
      <Banner type='info' closeIcon={null} icon={<IconInfoCircle />} className='!rounded-lg mb-3'>
        {t('将批量设置 ${count} 个模型在 ${channelCount} 个渠道中的映射')
          .replace('${count}', batchMappingAffectedInfo.modelCount)
          .replace('${channelCount}', batchMappingAffectedInfo.channelCount)}
      </Banner>
      <Input
        placeholder={t('统一请求模型名称')}
        value={batchMappingRequestModel}
        onChange={setBatchMappingRequestModel}
        showClear
      />
    </Modal>
  );
};

export default BatchMappingModal;
