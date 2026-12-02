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

// 模型列表纯函数：原样搬自 web/classic/src/pages/Models/index.jsx（B1-B11）。
// 只留数据形态，不含任何 UI 渲染（renderModelStatus 等留在 Phase 2 组件里）。

import { showError } from '../../helpers';

export const normalizeModelDetail = (model) => {
  if (typeof model === 'string') {
    return {
      key: model,
      model_name: model,
      channels: [],
      mapped: false,
      mappings: [],
    };
  }
  const modelName = model?.model_name || model?.id || '';
  return {
    key: modelName,
    model_name: modelName,
    channels: Array.isArray(model?.channels) ? model.channels : [],
    mapped: Boolean(model?.mapped),
    mappings: Array.isArray(model?.mappings) ? model.mappings : [],
  };
};

export const getChannelName = (channel) =>
  channel?.name || `#${channel?.id || channel?.channel_id}`;

export const getMappingDisplayName = (mapping, modelName) => {
  if (!mapping) return '';
  const actualModel = mapping.actual_model || mapping.source || '';
  const requestModel = mapping.request_model || mapping.target || '';
  if (actualModel === modelName) return requestModel;
  if (requestModel === modelName) return actualModel;
  return requestModel || actualModel || '';
};

export const splitModelMappingValues = (value) =>
  String(value ?? '')
    .split(',')
    .map((model) => model.trim())
    .filter(Boolean)
    .filter((model, index, models) => models.indexOf(model) === index);

export const joinModelMappingValues = (models) => splitModelMappingValues(models).join(',');

export const MODEL_TEST_STATUS = {
  untested: 0,
  available: 1,
  unavailable: 2,
};

export const MODEL_STATUS = {
  enabled: 1,
  disabled: 2,
  autoDisabled: 3,
};

export const getModelStatusText = (status, t) => {
  if (status === MODEL_STATUS.disabled) return t('已禁用');
  if (status === MODEL_STATUS.autoDisabled) return t('自动禁用');
  return t('已启用');
};

export const getModelStatusColor = (status) => {
  if (status === MODEL_STATUS.disabled) return 'red';
  if (status === MODEL_STATUS.autoDisabled) return 'orange';
  return 'green';
};

export const getModelTestStatusText = (status, t) => {
  if (status === MODEL_TEST_STATUS.available) return t('可用');
  if (status === MODEL_TEST_STATUS.unavailable) return t('不可用');
  return t('未测试');
};

export const getModelTestStatusColor = (status) => {
  if (status === MODEL_TEST_STATUS.available) return 'green';
  if (status === MODEL_TEST_STATUS.unavailable) return 'red';
  return 'grey';
};

export const appendResponseInfo = (message, response, t) => {
  if (!response) return message;
  return `${message}\n${t('返回信息')}：${response}`;
};

export const getTestItems = (record) => {
  const channels = Array.isArray(record?.channels) ? record.channels : [];
  const mappings = Array.isArray(record?.mappings) ? record.mappings : [];
  const channelById = new Map(
    channels.map((channel) => [channel.id ?? channel.channel_id, channel]),
  );

  if (mappings.length > 0) {
    return mappings.filter((mapping) => mapping.actual_model || mapping.source).map((mapping) => {
      const actualModel = mapping.actual_model || mapping.source || '';
      const requestModel = mapping.request_model || mapping.target || '';
      const channel = channelById.get(mapping.channel_id) || {
        id: mapping.channel_id,
        name: mapping.channel_name || `#${mapping.channel_id}`,
      };
      return {
        key: `${mapping.channel_id}-${actualModel}-${requestModel}`,
        channel,
        channelId: mapping.channel_id,
        channelName: mapping.channel_name || getChannelName(channel),
        actualModel,
        sourceModel: actualModel,
        requestModel,
        targetModel: actualModel,
        displayModel: actualModel,
        mapped: true,
        testStatus: mapping.test_status ?? 0,
        testTime: mapping.test_time ?? 0,
        responseTime: mapping.response_time ?? 0,
        testError: mapping.test_error || '',
        testResponse: mapping.test_response || '',
        status: mapping.status ?? MODEL_STATUS.enabled,
      };
    });
  }

  return channels.map((channel) => ({
    key: `${channel.id}-${record.model_name}`,
    channel,
    channelId: channel.id,
    channelName: getChannelName(channel),
    actualModel: record.model_name,
    sourceModel: record.model_name,
    requestModel: '',
    targetModel: record.model_name,
    displayModel: record.model_name,
    mapped: false,
    testStatus: channel.test_status ?? 0,
    testTime: channel.test_time ?? 0,
    responseTime: channel.response_time ?? 0,
    testError: channel.test_error || '',
    testResponse: channel.test_response || '',
    status: channel.status ?? MODEL_STATUS.enabled,
  }));
};

export const getEditRows = (record) => {
  const channels = Array.isArray(record?.channels) ? record.channels : [];
  const mappings = Array.isArray(record?.mappings) ? record.mappings : [];
  const normalizeChannelId = (channelId) => String(channelId ?? '');
  const mappingsByActual = new Map();
  mappings.forEach((mapping) => {
    const channelId = mapping.channel_id;
    const actualModel = mapping.actual_model || mapping.source || '';
    const requestModel = mapping.request_model || mapping.target || '';
    if (!channelId || !actualModel || !requestModel) return;
    const key = `${normalizeChannelId(channelId)}-${actualModel}`;
    const current = mappingsByActual.get(key) || {
      channelId,
      channelName: mapping.channel_name || `#${channelId}`,
      actualModel,
      requestModels: [],
      mapping,
    };
    current.requestModels = Array.from(new Set([...current.requestModels, requestModel]));
    mappingsByActual.set(key, current);
  });
  const channelIds = new Set(
    channels.map((channel) => normalizeChannelId(channel.id ?? channel.channel_id)),
  );

  const channelRows = channels.map((channel) => {
    const channelId = channel.id ?? channel.channel_id;
    const mappingGroup = mappingsByActual.get(`${normalizeChannelId(channelId)}-${record.model_name}`);
    return {
      key: `${channelId}-${record.model_name}`,
      channelId,
      channelName: mappingGroup?.channelName || getChannelName(channel),
      actualModel: record.model_name,
      requestModels: mappingGroup?.requestModels.join(',') || '',
      testStatus: channel.test_status ?? 0,
      testTime: channel.test_time ?? 0,
      responseTime: channel.response_time ?? 0,
      testError: channel.test_error || '',
      testResponse: channel.test_response || '',
      status: channel.status ?? MODEL_STATUS.enabled,
    };
  });

  const orphanMappingRows = mappings
    .filter((mapping) => !channelIds.has(normalizeChannelId(mapping.channel_id)))
    .filter((mapping, index, list) => {
      const actualModel = mapping.actual_model || mapping.source || '';
      return list.findIndex((item) =>
        normalizeChannelId(item.channel_id) === normalizeChannelId(mapping.channel_id) &&
        (item.actual_model || item.source || '') === actualModel,
      ) === index;
    })
    .map((mapping) => {
      const actualModel = mapping.actual_model || mapping.source || '';
      const mappingGroup = mappingsByActual.get(`${normalizeChannelId(mapping.channel_id)}-${actualModel}`);
      return {
        key: `${mapping.channel_id}-${actualModel}`,
        channelId: mapping.channel_id,
        channelName: mapping.channel_name || `#${mapping.channel_id}`,
        actualModel,
        requestModels: mappingGroup?.requestModels.join(',') || '',
        testStatus: mapping.test_status ?? 0,
        testTime: mapping.test_time ?? 0,
        responseTime: mapping.response_time ?? 0,
        testError: mapping.test_error || '',
        testResponse: mapping.test_response || '',
        status: mapping.status ?? MODEL_STATUS.enabled,
      };
    });

  return [...channelRows, ...orphanMappingRows];
};

export const parseModelMapping = (modelMapping, t) => {
  if (!modelMapping) return {};
  try {
    const parsed = JSON.parse(modelMapping);
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? parsed
      : {};
  } catch (error) {
    showError(t('JSON解析错误:') + error.message);
    return null;
  }
};
