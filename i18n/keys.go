package i18n

// Message keys for i18n translations
// Use these constants instead of hardcoded strings

// Common error messages
const (
	MsgInvalidParams  = "common.invalid_params"
	MsgDatabaseError  = "common.database_error"
	MsgGenerateFailed = "common.generate_failed"
	MsgUpdateFailed   = "common.update_failed"
	MsgBatchTooMany   = "common.batch_too_many"
)

// Auth middleware messages
const (
	MsgAuthNotLoggedIn           = "auth.not_logged_in"
	MsgAuthAccessTokenInvalid    = "auth.access_token_invalid"
	MsgAuthUserInfoInvalid       = "auth.user_info_invalid"
	MsgAuthUserIdNotProvided     = "auth.user_id_not_provided"
	MsgAuthUserIdFormatError     = "auth.user_id_format_error"
	MsgAuthUserIdMismatch        = "auth.user_id_mismatch"
	MsgAuthUserBanned            = "auth.user_banned"
	MsgAuthInsufficientPrivilege = "auth.insufficient_privilege"
)

// Token related messages
const (
	MsgTokenNameTooLong         = "token.name_too_long"
	MsgTokenGenerateFailed      = "token.generate_failed"
	MsgTokenGetInfoFailed       = "token.get_info_failed"
	MsgTokenExpiredCannotEnable = "token.expired_cannot_enable"
	MsgTokenInvalid             = "token.invalid"
	MsgTokenNotProvided         = "token.not_provided"
	MsgTokenExpired             = "token.expired"
)

// User related messages
const (
	MsgUserPasswordLoginDisabled   = "user.password_login_disabled"
	MsgUserUsernameOrPasswordError = "user.username_or_password_error"
	MsgUserSessionSaveFailed       = "user.session_save_failed"
	MsgUserRequire2FA              = "user.require_2fa"
	MsgUserCannotDeleteRootUser    = "user.cannot_delete_root_user"
)

// Setting related messages
const (
	MsgSettingInvalidType      = "setting.invalid_type"
	MsgSettingWebhookEmpty     = "setting.webhook_empty"
	MsgSettingWebhookInvalid   = "setting.webhook_invalid"
	MsgSettingEmailInvalid     = "setting.email_invalid"
	MsgSettingBarkUrlEmpty     = "setting.bark_url_empty"
	MsgSettingBarkUrlInvalid   = "setting.bark_url_invalid"
	MsgSettingGotifyUrlEmpty   = "setting.gotify_url_empty"
	MsgSettingGotifyTokenEmpty = "setting.gotify_token_empty"
	MsgSettingGotifyUrlInvalid = "setting.gotify_url_invalid"
	MsgSettingUrlMustHttp      = "setting.url_must_http"
	MsgSettingSaved            = "setting.saved"
)

// Model layer error messages (for translation in controller)
const (
	MsgUuidDuplicate = "common.uuid_duplicate"
	MsgInvalidInput  = "common.invalid_input"
)

// Distributor related messages
const (
	MsgDistributorInvalidRequest          = "distributor.invalid_request"
	MsgDistributorInvalidChannelId        = "distributor.invalid_channel_id"
	MsgDistributorChannelDisabled         = "distributor.channel_disabled"
	MsgDistributorAffinityChannelDisabled = "distributor.affinity_channel_disabled"
	MsgDistributorTokenNoModelAccess      = "distributor.token_no_model_access"
	MsgDistributorTokenModelForbidden     = "distributor.token_model_forbidden"
	MsgDistributorModelNameRequired       = "distributor.model_name_required"
	MsgDistributorInvalidPlayground       = "distributor.invalid_playground_request"
	MsgDistributorGetChannelFailed        = "distributor.get_channel_failed"
	MsgDistributorNoAvailableChannel      = "distributor.no_available_channel"
	MsgDistributorModelNotFound           = "distributor.model_not_found"
)
