package models

import "github.com/jmoiron/sqlx"

// Queries contains all prepared SQL queries.
type Queries struct {
	AxmGetDynamicListIDs      *sqlx.Stmt `query:"axm-get-dynamic-list-ids"`
	AxmPickDynamic            *sqlx.Stmt `query:"axm-pick-dynamic"`
	AxmPickSample             *sqlx.Stmt `query:"axm-pick-sample"`
	AxmPickState              *sqlx.Stmt `query:"axm-pick-state"`
	AxmPickCurrentSample      *sqlx.Stmt `query:"axm-pick-current-sample"`
	AxmPickLockList           *sqlx.Stmt `query:"axm-pick-lock-list"`
	AxmPickOldFilter          *sqlx.Stmt `query:"axm-pick-old-filter"`
	AxmPickClear              *sqlx.Stmt `query:"axm-pick-clear"`
	AxmPickPrune              *sqlx.Stmt `query:"axm-pick-prune"`
	AxmPickInsert             *sqlx.Stmt `query:"axm-pick-insert"`
	AxmTrashSavePicks         *sqlx.Stmt `query:"axm-trash-save-picks"`
	AxmTrashClearPicks        *sqlx.Stmt `query:"axm-trash-clear-picks"`
	AxmTrashRestorePicks      *sqlx.Stmt `query:"axm-trash-restore-picks"`
	AxmDynamicListCounts      *sqlx.Stmt `query:"axm-dynamic-list-counts"`
	AxmPreviewDynamicFilter   *sqlx.Stmt `query:"axm-preview-dynamic-filter"`
	AxmPreviewDynamicSample   *sqlx.Stmt `query:"axm-preview-dynamic-sample"`
	AxmPreviewDynamicExcluded *sqlx.Stmt `query:"axm-preview-dynamic-excluded"`

	AxmRecentExcludeCounts *sqlx.Stmt `query:"axm-recent-exclude-counts"`
	AxmRecentSendsCoverage *sqlx.Stmt `query:"axm-recent-sends-coverage"`
	AxmGetRecentRule       *sqlx.Stmt `query:"axm-get-recent-rule"`
	AxmUpsertRecentRule    *sqlx.Stmt `query:"axm-upsert-recent-rule"`
	AxmDeleteRecentRule    *sqlx.Stmt `query:"axm-delete-recent-rule"`
	AxmRecentTeamTags      *sqlx.Stmt `query:"axm-recent-team-tags"`
	AxmGetRecentCampaign   *sqlx.Stmt `query:"axm-get-recent-campaign"`
	AxmRecentSourceCamps   *sqlx.Stmt `query:"axm-recent-source-campaigns"`
	AxmLockRecentCampaign  *sqlx.Stmt `query:"axm-lock-recent-campaign"`
	AxmRecentCampaignLists *sqlx.Stmt `query:"axm-recent-campaign-lists"`
	AxmRecentSourceLists   *sqlx.Stmt `query:"axm-recent-source-lists"`
	AxmRecentAddMembers    *sqlx.Stmt `query:"axm-recent-add-members"`
	AxmRecentReadableLists *sqlx.Stmt `query:"axm-recent-readable-lists"`
	AxmTouchRecentCampaign *sqlx.Stmt `query:"axm-touch-recent-campaign"`
	AxmRecentEvaluateBatch *sqlx.Stmt `query:"axm-recent-evaluate-batch"`
	AxmRecentHoldBatch     *sqlx.Stmt `query:"axm-recent-hold-batch"`
	AxmRecentHasRule       *sqlx.Stmt `query:"axm-recent-has-rule"`
	AxmRecentHeldCount     *sqlx.Stmt `query:"axm-recent-held-count"`

	AxmAddressCheckCount         *sqlx.Stmt `query:"axm-address-check-count"`
	AxmAddressCheckAudience      *sqlx.Stmt `query:"axm-address-check-audience"`
	AxmAddressCheckDynamic       *sqlx.Stmt `query:"axm-address-check-dynamic"`
	AxmAddressCheckCountOptin    *sqlx.Stmt `query:"axm-address-check-count-optin"`
	AxmAddressCheckAudienceOptin *sqlx.Stmt `query:"axm-address-check-audience-optin"`
	AxmAddressCheckLinked        *sqlx.Stmt `query:"axm-address-check-linked"`

	AxmAddressFacts             *sqlx.Stmt `query:"axm-address-facts"`
	AxmBounceAddress            *sqlx.Stmt `query:"axm-bounce-address"`
	AxmBouncedOrphan            *sqlx.Stmt `query:"axm-bounced-orphan"`
	AxmBouncedUnlessRecorded    *sqlx.Stmt `query:"axm-bounced-unless-recorded"`
	AxmBouncedReleaseSubscriber *sqlx.Stmt `query:"axm-bounced-release-subscriber"`

	AxmPreflightAudience        *sqlx.Stmt `query:"axm-preflight-audience"`
	AxmPreflightHasRecipient    *sqlx.Stmt `query:"axm-preflight-has-recipient"`
	AxmPreflightListedRecipient *sqlx.Stmt `query:"axm-preflight-listed-recipient"`
	AxmRevertEmptyScheduled     *sqlx.Stmt `query:"axm-revert-empty-scheduled"`
	AxmScheduledByTemplate      *sqlx.Stmt `query:"axm-scheduled-by-template"`
	AxmScheduledSenders         *sqlx.Stmt `query:"axm-scheduled-senders"`
	AxmPreflightSample          *sqlx.Stmt `query:"axm-preflight-sample"`
	AxmPreflightEmptyAttribs    *sqlx.Stmt `query:"axm-preflight-empty-attribs"`
	AxmSendQuotaUsage           *sqlx.Stmt `query:"axm-send-quota-usage"`
	AxmSendQuotaOthers          *sqlx.Stmt `query:"axm-send-quota-others"`
	AxmSendQuotaLeft            *sqlx.Stmt `query:"axm-send-quota-left"`
	AxmCampaignForSendCheck     *sqlx.Stmt `query:"axm-campaign-for-send-check"`
	AxmLastSizeBlock            *sqlx.Stmt `query:"axm-last-size-block"`

	AxmDrawLock                    *sqlx.Stmt `query:"axm-draw-lock"`
	AxmDrawSource                  *sqlx.Stmt `query:"axm-draw-source"`
	AxmDrawCounts                  *sqlx.Stmt `query:"axm-draw-counts"`
	AxmDrawNames                   *sqlx.Stmt `query:"axm-draw-names"`
	AxmDrawCreateList              *sqlx.Stmt `query:"axm-draw-create-list"`
	AxmDrawAddMembers              *sqlx.Stmt `query:"axm-draw-add-members"`
	AxmDrawRecord                  *sqlx.Stmt `query:"axm-draw-record"`
	AxmGetListDraws                *sqlx.Stmt `query:"axm-get-list-draws"`
	AxmGetListCampaigns            *sqlx.Stmt `query:"axm-get-list-campaigns"`
	AxmReactionTracking            *sqlx.Stmt `query:"axm-reaction-tracking"`
	AxmReactionCampaignLists       *sqlx.Stmt `query:"axm-reaction-campaign-lists"`
	AxmReactionCounts              *sqlx.Stmt `query:"axm-reaction-counts"`
	AxmReactionSample              *sqlx.Stmt `query:"axm-reaction-sample"`
	AxmReactionAddMembers          *sqlx.Stmt `query:"axm-reaction-add-members"`
	AxmFollowupExisting            *sqlx.Stmt `query:"axm-followup-existing"`
	AxmFollowupIsFollowup          *sqlx.Stmt `query:"axm-followup-is-followup"`
	AxmFollowupInsert              *sqlx.Stmt `query:"axm-followup-insert"`
	AxmFollowupGet                 *sqlx.Stmt `query:"axm-followup-get"`
	AxmFollowupByIDs               *sqlx.Stmt `query:"axm-followup-by-ids"`
	AxmFollowupClaimLock           *sqlx.Stmt `query:"axm-followup-claim-lock"`
	AxmFollowupClaimRecipients     *sqlx.Stmt `query:"axm-followup-claim-recipients"`
	AxmFollowupClaim               *sqlx.Stmt `query:"axm-followup-claim"`
	AxmFollowupToSend              *sqlx.Stmt `query:"axm-followup-to-send"`
	AxmFollowupPickup              *sqlx.Stmt `query:"axm-followup-pickup"`
	AxmFollowupRecount             *sqlx.Stmt `query:"axm-followup-recount"`
	AxmFollowupSentIDs             *sqlx.Stmt `query:"axm-followup-sent-ids"`
	AxmFollowupFinishEmpty         *sqlx.Stmt `query:"axm-followup-finish-empty"`
	AxmFollowupMembers             *sqlx.Stmt `query:"axm-followup-members"`
	AxmFollowupReactionsNow        *sqlx.Stmt `query:"axm-followup-reactions-now"`
	AxmFollowupLockOriginal        *sqlx.Stmt `query:"axm-followup-lock-original"`
	AxmFollowupRecipientsNow       *sqlx.Stmt `query:"axm-followup-recipients-now"`
	AxmTrackingOffStart            *sqlx.Stmt `query:"axm-tracking-off-start"`
	AxmTrackingOffEnd              *sqlx.Stmt `query:"axm-tracking-off-end"`
	AxmFollowupPending             *sqlx.Stmt `query:"axm-followup-pending"`
	AxmFollowupRecord              *sqlx.Stmt `query:"axm-followup-record"`
	AxmGetColumnPresets            *sqlx.Stmt `query:"axm-get-column-presets"`
	AxmGetColumnPreset             *sqlx.Stmt `query:"axm-get-column-preset"`
	AxmColumnPresetExists          *sqlx.Stmt `query:"axm-column-preset-exists"`
	AxmCreateColumnPreset          *sqlx.Stmt `query:"axm-create-column-preset"`
	AxmUpdateColumnPreset          *sqlx.Stmt `query:"axm-update-column-preset"`
	AxmDeleteColumnPreset          *sqlx.Stmt `query:"axm-delete-column-preset"`
	AxmColumnPresetUsage           *sqlx.Stmt `query:"axm-column-preset-usage"`
	AxmColumnPresetListNames       *sqlx.Stmt `query:"axm-column-preset-list-names"`
	AxmResetPresetLists            *sqlx.Stmt `query:"axm-reset-preset-lists"`
	AxmGetTeams                    *sqlx.Stmt `query:"axm-get-teams"`
	AxmGetTeamMembers              *sqlx.Stmt `query:"axm-get-team-members"`
	AxmGetTeamRole                 *sqlx.Stmt `query:"axm-get-team-role"`
	AxmSESTenantInputs             *sqlx.Stmt `query:"axm-ses-tenant-inputs"`
	AxmSESTenantSettings           *sqlx.Stmt `query:"axm-ses-tenant-settings"`
	AxmNextSESTenants              *sqlx.Stmt `query:"axm-next-ses-tenants"`
	AxmCountTeamRoles              *sqlx.Stmt `query:"axm-count-team-roles"`
	AxmCreateTeamRole              *sqlx.Stmt `query:"axm-create-team-role"`
	AxmUpdateTeamRole              *sqlx.Stmt `query:"axm-update-team-role"`
	AxmRetagLists                  *sqlx.Stmt `query:"axm-retag-lists"`
	AxmDeleteTeamRole              *sqlx.Stmt `query:"axm-delete-team-role"`
	AxmCountListRoleUsers          *sqlx.Stmt `query:"axm-count-list-role-users"`
	AxmCountTeamLists              *sqlx.Stmt `query:"axm-count-team-lists"`
	AxmUserRoleFacts               *sqlx.Stmt `query:"axm-user-role-facts"`
	AxmTeamCandidateUsers          *sqlx.Stmt `query:"axm-team-candidate-users"`
	AxmUserRoleTeamUse             *sqlx.Stmt `query:"axm-user-role-team-use"`
	AxmCampaignListsWithin         *sqlx.Stmt `query:"axm-campaign-lists-within"`
	AxmCampaignGoneLists           *sqlx.Stmt `query:"axm-campaign-gone-lists"`
	AxmReleaseTeamMembers          *sqlx.Stmt `query:"axm-release-team-members"`
	AxmAssignTeamMembers           *sqlx.Stmt `query:"axm-assign-team-members"`
	AxmApplyTeamUserRole           *sqlx.Stmt `query:"axm-apply-team-user-role"`
	AxmVisibleTeams                *sqlx.Stmt `query:"axm-visible-teams"`
	AxmTeamlessListIDs             *sqlx.Stmt `query:"axm-teamless-list-ids"`
	AxmSubscriberOtherTeams        *sqlx.Stmt `query:"axm-subscriber-other-teams"`
	AxmSubscriberLocked            *sqlx.Stmt `query:"axm-subscriber-locked"`
	AxmLockSubscribers             *sqlx.Stmt `query:"axm-lock-subscribers"`
	AxmLockSubscriberEmail         *sqlx.Stmt `query:"axm-lock-subscriber-email"`
	AxmBounceSubscribers           *sqlx.Stmt `query:"axm-bounce-subscribers"`
	AxmDeleteBouncesOf             *sqlx.Stmt `query:"axm-delete-bounces-of"`
	AxmBouncedSubscribers          *sqlx.Stmt `query:"axm-bounced-subscribers"`
	AxmBounceRowsLock              *sqlx.Stmt `query:"axm-bounce-rows-lock"`
	AxmBouncedAmong                *sqlx.Stmt `query:"axm-bounced-among"`
	AxmUpdateSubscriberLists       *sqlx.Stmt `query:"axm-update-subscriber-lists"`
	AxmQuerySubscribersMulti       string     `query:"axm-query-subscribers-multi"`
	AxmQuerySubscribersMultiCount  string     `query:"axm-query-subscribers-multi-count"`
	NextCampaignSubscribersDynamic *sqlx.Stmt `query:"next-campaign-subscribers-dynamic"`
	ListSenderAddresses            *sqlx.Stmt `query:"list-sender-addresses"`
	GetSenderAddress               *sqlx.Stmt `query:"get-sender-address"`
	UpsertSenderAddress            *sqlx.Stmt `query:"upsert-sender-address"`
	GetSenderToken                 *sqlx.Stmt `query:"get-sender-token"`
	VerifySenderToken              *sqlx.Stmt `query:"verify-sender-token"`
	DeleteSenderAddress            *sqlx.Stmt `query:"delete-sender-address"`
	SenderAddressInUse             *sqlx.Stmt `query:"sender-address-in-use"`
	UpdateCampaignFrom             *sqlx.Stmt `query:"update-campaign-from"`
	AxmRecordCampaignSends         *sqlx.Stmt `query:"axm-record-campaign-sends"`
	AxmMarkSendOpened              *sqlx.Stmt `query:"axm-mark-send-opened"`
	AxmMarkSendClicked             *sqlx.Stmt `query:"axm-mark-send-clicked"`
	AxmCountCampaignSends          *sqlx.Stmt `query:"axm-count-campaign-sends"`
	AxmGetCampaignSentIDs          *sqlx.Stmt `query:"axm-get-campaign-sent-ids"`
	AxmDeleteCampaignSends         *sqlx.Stmt `query:"axm-delete-campaign-sends"`
	AxmSenderCampaignStatus        *sqlx.Stmt `query:"axm-sender-campaign-status"`
	AxmNextCampaignCandidates      *sqlx.Stmt `query:"axm-next-campaign-candidates"`
	AxmSizeBlock                   *sqlx.Stmt `query:"axm-size-block"`
	AxmSizeBlockStatus             *sqlx.Stmt `query:"axm-size-block-status"`
	AxmRecordSendSkips             *sqlx.Stmt `query:"axm-record-send-skips"`
	AxmSendSkips                   *sqlx.Stmt `query:"axm-send-skips"`

	AxmInsertAudit *sqlx.Stmt `query:"axm-insert-audit"`
	AxmAuditUsers  *sqlx.Stmt `query:"axm-audit-users"`
	AxmDeleteAudit *sqlx.Stmt `query:"axm-delete-audit"`
	AxmQueryAudit  string     `query:"axm-query-audit"`

	AxmLockCampaignsToDelete  *sqlx.Stmt `query:"axm-lock-campaigns-to-delete"`
	AxmDeleteCampaignsGuarded *sqlx.Stmt `query:"axm-delete-campaigns-guarded"`

	AxmTrashResolveLists *sqlx.Stmt `query:"axm-trash-resolve-lists"`
	AxmTrashBusyLists    *sqlx.Stmt `query:"axm-trash-busy-lists"`
	AxmTrashLockLists    *sqlx.Stmt `query:"axm-trash-lock-lists"`
	AxmTrashSaveLists    *sqlx.Stmt `query:"axm-trash-save-lists"`
	AxmTrashClearSubs    *sqlx.Stmt `query:"axm-trash-clear-subs"`
	AxmTrashSaveSubs     *sqlx.Stmt `query:"axm-trash-save-subs"`
	AxmGetListTrash      *sqlx.Stmt `query:"axm-get-list-trash"`
	AxmTrashLock         *sqlx.Stmt `query:"axm-trash-lock"`
	AxmTrashRestoreList  *sqlx.Stmt `query:"axm-trash-restore-list"`
	AxmTrashRestoreMark  *sqlx.Stmt `query:"axm-trash-restore-mark"`
	AxmTrashRestoreSubs  *sqlx.Stmt `query:"axm-trash-restore-subs"`
	AxmTrashRestoreCamps *sqlx.Stmt `query:"axm-trash-restore-campaigns"`
	AxmTrashRestoreRoles *sqlx.Stmt `query:"axm-trash-restore-roles"`
	AxmTrashRestoreDraws *sqlx.Stmt `query:"axm-trash-restore-draws"`
	AxmTrashDrop         *sqlx.Stmt `query:"axm-trash-drop"`
	AxmTrashPurge        *sqlx.Stmt `query:"axm-trash-purge"`

	AxmSubscriberCountriesAll      *sqlx.Stmt `query:"axm-subscriber-countries-all"`
	AxmSubscriberCountriesList     *sqlx.Stmt `query:"axm-subscriber-countries-list"`
	AxmSubscriberCountriesDynamic  *sqlx.Stmt `query:"axm-subscriber-countries-dynamic"`
	AxmSubscriberCountriesListHead *sqlx.Stmt `query:"axm-subscriber-countries-list-head"`
	AxmSubscriberCountriesChoices  *sqlx.Stmt `query:"axm-subscriber-countries-choices"`
	AxmStatsCampaigns              *sqlx.Stmt `query:"axm-stats-campaigns"`
	AxmStatsFlow                   *sqlx.Stmt `query:"axm-stats-flow"`
	AxmStatsFlowDaily              *sqlx.Stmt `query:"axm-stats-flow-daily"`
	AxmStatsFlowTarget             *sqlx.Stmt `query:"axm-stats-flow-target"`
	AxmStatsFollowupVersion        *sqlx.Stmt `query:"axm-stats-followup-version"`
	AxmStatsOverlap                *sqlx.Stmt `query:"axm-stats-overlap"`
	AxmStatsRecipients             *sqlx.Stmt `query:"axm-stats-recipients"`
	AxmStatsTeams                  *sqlx.Stmt `query:"axm-stats-teams"`

	GetDashboardCharts *sqlx.Stmt `query:"get-dashboard-charts"`
	GetDashboardCounts *sqlx.Stmt `query:"get-dashboard-counts"`

	InsertSubscriber                *sqlx.Stmt `query:"insert-subscriber"`
	UpsertSubscriber                *sqlx.Stmt `query:"upsert-subscriber"`
	UpsertBlocklistSubscriber       *sqlx.Stmt `query:"upsert-blocklist-subscriber"`
	GetSubscriber                   *sqlx.Stmt `query:"get-subscriber"`
	HasSubscriberLists              *sqlx.Stmt `query:"has-subscriber-list"`
	GetSubscribersByEmails          *sqlx.Stmt `query:"get-subscribers-by-emails"`
	GetSubscriberLists              *sqlx.Stmt `query:"get-subscriber-lists"`
	GetSubscriptions                *sqlx.Stmt `query:"get-subscriptions"`
	GetSubscriberListsLazy          *sqlx.Stmt `query:"get-subscriber-lists-lazy"`
	UpdateSubscriber                *sqlx.Stmt `query:"update-subscriber"`
	UpdateSubscriberWithLists       *sqlx.Stmt `query:"update-subscriber-with-lists"`
	BlocklistSubscribers            *sqlx.Stmt `query:"blocklist-subscribers"`
	AddSubscribersToLists           *sqlx.Stmt `query:"add-subscribers-to-lists"`
	DeleteSubscriptions             *sqlx.Stmt `query:"delete-subscriptions"`
	DeleteUnconfirmedSubscriptions  *sqlx.Stmt `query:"delete-unconfirmed-subscriptions"`
	ConfirmSubscriptionOptin        *sqlx.Stmt `query:"confirm-subscription-optin"`
	UnsubscribeSubscribersFromLists *sqlx.Stmt `query:"unsubscribe-subscribers-from-lists"`
	DeleteSubscribers               *sqlx.Stmt `query:"delete-subscribers"`
	DeleteBlocklistedSubscribers    *sqlx.Stmt `query:"delete-blocklisted-subscribers"`
	DeleteOrphanSubscribers         *sqlx.Stmt `query:"delete-orphan-subscribers"`
	UnsubscribeByCampaign           *sqlx.Stmt `query:"unsubscribe-by-campaign"`
	ExportSubscriberData            *sqlx.Stmt `query:"export-subscriber-data"`
	GetSubscriberActivity           *sqlx.Stmt `query:"get-subscriber-activity"`

	// Non-prepared arbitrary subscriber queries.
	QuerySubscribers                       string     `query:"query-subscribers"`
	QuerySubscribersCount                  string     `query:"query-subscribers-count"`
	QuerySubscribersCountAll               *sqlx.Stmt `query:"query-subscribers-count-all"`
	QuerySubscribersForExport              string     `query:"query-subscribers-for-export"`
	QuerySubscribersTpl                    string     `query:"query-subscribers-template"`
	DeleteSubscribersByQuery               string     `query:"delete-subscribers-by-query"`
	AddSubscribersToListsByQuery           string     `query:"add-subscribers-to-lists-by-query"`
	BlocklistSubscribersByQuery            string     `query:"blocklist-subscribers-by-query"`
	DeleteSubscriptionsByQuery             string     `query:"delete-subscriptions-by-query"`
	UnsubscribeSubscribersFromListsByQuery string     `query:"unsubscribe-subscribers-from-lists-by-query"`

	CreateList      *sqlx.Stmt `query:"create-list"`
	QueryLists      string     `query:"query-lists"`
	GetLists        *sqlx.Stmt `query:"get-lists"`
	GetListsByOptin *sqlx.Stmt `query:"get-lists-by-optin"`
	GetListTypes    *sqlx.Stmt `query:"get-list-types"`
	UpdateList      *sqlx.Stmt `query:"update-list"`
	UpdateListsDate *sqlx.Stmt `query:"update-lists-date"`
	DeleteLists     *sqlx.Stmt `query:"delete-lists"`

	CreateCampaign        *sqlx.Stmt `query:"create-campaign"`
	QueryCampaigns        string     `query:"query-campaigns"`
	GetCampaign           *sqlx.Stmt `query:"get-campaign"`
	GetCampaignForPreview *sqlx.Stmt `query:"get-campaign-for-preview"`
	GetCampaignStats      *sqlx.Stmt `query:"get-campaign-stats"`
	GetCampaignStatus     *sqlx.Stmt `query:"get-campaign-status"`
	GetArchivedCampaigns  *sqlx.Stmt `query:"get-archived-campaigns"`
	CampaignHasLists      *sqlx.Stmt `query:"campaign-has-lists"`

	// These two queries are read as strings and based on settings.individual_tracking=on/off,
	// are interpolated and copied to view and click counts. Same query, different tables.
	GetCampaignAnalyticsCounts string     `query:"get-campaign-analytics-counts"`
	GetCampaignViewCounts      *sqlx.Stmt `query:"get-campaign-view-counts"`
	GetCampaignClickCounts     *sqlx.Stmt `query:"get-campaign-click-counts"`
	GetCampaignLinkCounts      *sqlx.Stmt `query:"get-campaign-link-counts"`
	GetCampaignBounceCounts    *sqlx.Stmt `query:"get-campaign-bounce-counts"`
	DeleteCampaignViews        *sqlx.Stmt `query:"delete-campaign-views"`
	DeleteCampaignLinkClicks   *sqlx.Stmt `query:"delete-campaign-link-clicks"`
	ExportCampaignViews        *sqlx.Stmt `query:"export-campaign-views"`
	ExportCampaignLinkClicks   *sqlx.Stmt `query:"export-campaign-link-clicks"`

	NextCampaigns            *sqlx.Stmt `query:"next-campaigns"`
	GetRunningCampaign       *sqlx.Stmt `query:"get-running-campaign"`
	NextCampaignSubscribers  *sqlx.Stmt `query:"next-campaign-subscribers"`
	GetOneCampaignSubscriber *sqlx.Stmt `query:"get-one-campaign-subscriber"`
	UpdateCampaign           *sqlx.Stmt `query:"update-campaign"`
	UpdateCampaignStatus     *sqlx.Stmt `query:"update-campaign-status"`
	UpdateCampaignCounts     *sqlx.Stmt `query:"update-campaign-counts"`
	UpdateCampaignArchive    *sqlx.Stmt `query:"update-campaign-archive"`
	RegisterCampaignView     *sqlx.Stmt `query:"register-campaign-view"`
	DeleteCampaign           *sqlx.Stmt `query:"delete-campaign"`
	DeleteCampaigns          *sqlx.Stmt `query:"delete-campaigns"`

	InsertMedia *sqlx.Stmt `query:"insert-media"`
	GetMedia    *sqlx.Stmt `query:"get-media"`
	QueryMedia  *sqlx.Stmt `query:"query-media"`
	DeleteMedia *sqlx.Stmt `query:"delete-media"`

	CreateTemplate     *sqlx.Stmt `query:"create-template"`
	GetTemplates       *sqlx.Stmt `query:"get-templates"`
	UpdateTemplate     *sqlx.Stmt `query:"update-template"`
	SetDefaultTemplate *sqlx.Stmt `query:"set-default-template"`
	DeleteTemplate     *sqlx.Stmt `query:"delete-template"`

	CreateLink        *sqlx.Stmt `query:"create-link"`
	GetLinkURL        *sqlx.Stmt `query:"get-link-url"`
	RegisterLinkClick *sqlx.Stmt `query:"register-link-click"`

	GetSettings         *sqlx.Stmt `query:"get-settings"`
	UpdateSettings      *sqlx.Stmt `query:"update-settings"`
	UpdateSettingsByKey *sqlx.Stmt `query:"update-settings-by-key"`

	// GetStats *sqlx.Stmt `query:"get-stats"`
	RecordBounce                *sqlx.Stmt `query:"record-bounce"`
	QueryBounces                string     `query:"query-bounces"`
	BlocklistBouncedSubscribers *sqlx.Stmt `query:"blocklist-bounced-subscribers"`
	DeleteBounces               *sqlx.Stmt `query:"delete-bounces"`
	DeleteBouncesBySubscriber   *sqlx.Stmt `query:"delete-bounces-by-subscriber"`
	GetDBInfo                   string     `query:"get-db-info"`

	CreateUser         *sqlx.Stmt `query:"create-user"`
	UpdateUser         *sqlx.Stmt `query:"update-user"`
	UpdateUserProfile  *sqlx.Stmt `query:"update-user-profile"`
	UpdateUserLogin    *sqlx.Stmt `query:"update-user-login"`
	SetUserTwoFA       *sqlx.Stmt `query:"set-user-twofa"`
	DeleteUsers        *sqlx.Stmt `query:"delete-users"`
	GetUsers           *sqlx.Stmt `query:"get-users"`
	GetUser            *sqlx.Stmt `query:"get-user"`
	GetAPITokens       *sqlx.Stmt `query:"get-api-tokens"`
	LoginUser          *sqlx.Stmt `query:"login-user"`
	DeleteUserSessions *sqlx.Stmt `query:"delete-user-sessions"`

	CreateRole            *sqlx.Stmt `query:"create-role"`
	GetUserRoles          *sqlx.Stmt `query:"get-user-roles"`
	GetListRoles          *sqlx.Stmt `query:"get-list-roles"`
	UpdateRole            *sqlx.Stmt `query:"update-role"`
	DeleteRole            *sqlx.Stmt `query:"delete-role"`
	UpsertListPermissions *sqlx.Stmt `query:"upsert-list-permissions"`
	DeleteListPermission  *sqlx.Stmt `query:"delete-list-permission"`

	// AXM (LST-112): the same statements as text, for the transaction that locks the people in a
	// statement of its own and blocks them in the next (core.blockLockedTx). A prepared statement
	// belongs to one database handle; a transaction takes the text.
	AxmLockSubscribersSQL     string `query:"axm-lock-subscribers"`
	AxmLockSubscriberUUIDSQL  string `query:"axm-lock-subscriber-uuid"`
	AxmKeyShareSubscribersSQL string `query:"axm-key-share-subscribers"`
	BlocklistSubscribersSQL   string `query:"blocklist-subscribers"`
	UnsubscribeByCampaignSQL  string `query:"unsubscribe-by-campaign"`
}
