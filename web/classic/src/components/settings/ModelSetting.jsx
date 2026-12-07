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

import React from 'react';
import { Card, Spin } from '@douyinfe/semi-ui';
import { useSettingOptions } from './useSettingOptions';
import SettingGeminiModel from '../../pages/Setting/Model/SettingGeminiModel';
import SettingClaudeModel from '../../pages/Setting/Model/SettingClaudeModel';
import SettingGlobalModel from '../../pages/Setting/Model/SettingGlobalModel';

// 模型 tab：全局卡（透传/思考黑名单/Responses 兼容）+ Gemini + Claude。
// 渠道亲和性与 Ping 保活已移至渠道 tab。
const ModelSetting = () => {
  const { inputs, loading, refresh } = useSettingOptions(
    {
      'global.pass_through_request_enabled': false,
      'global.thinking_model_blacklist': '[]',
      'global.chat_completions_to_responses_policy': '{}',
      'gemini.safety_settings': '',
      'gemini.version_settings': '',
      'gemini.supported_imagine_models': '',
      'gemini.thinking_adapter_enabled': false,
      'gemini.thinking_adapter_budget_tokens_percentage': 0.6,
      'gemini.function_call_thought_signature_enabled': true,
      'gemini.remove_function_response_id_enabled': true,
      'claude.model_headers_settings': '',
      'claude.thinking_adapter_enabled': true,
      'claude.default_max_tokens': '',
      'claude.thinking_adapter_budget_tokens_percentage': 0.8,
    },
    {
      jsonKeys: [
        'gemini.safety_settings',
        'gemini.version_settings',
        'claude.model_headers_settings',
        'claude.default_max_tokens',
        'gemini.supported_imagine_models',
        'global.thinking_model_blacklist',
        'global.chat_completions_to_responses_policy',
      ],
    },
  );

  return (
    <Spin spinning={loading} size='large'>
      <Card style={{ marginTop: '10px' }}>
        <SettingGlobalModel options={inputs} refresh={refresh} />
      </Card>
      <Card style={{ marginTop: '10px' }}>
        <SettingGeminiModel options={inputs} refresh={refresh} />
      </Card>
      <Card style={{ marginTop: '10px' }}>
        <SettingClaudeModel options={inputs} refresh={refresh} />
      </Card>
    </Spin>
  );
};

export default ModelSetting;
