import { ToastProgrammatic as Toast } from 'buefy';
import axios from 'axios';
import qs from 'qs';
import store from '../store';
import { models } from '../constants';
import Utils from '../utils';

const http = axios.create({
  baseURL: import.meta.env.VUE_APP_ROOT_URL || '/',
  withCredentials: false,
  responseType: 'json',

  // Override the default serializer to switch params from becoming []id=a&[]id=b ...
  // in GET and DELETE requests to id=a&id=b.
  paramsSerializer: (params) => qs.stringify(params, { arrayFormat: 'repeat' }),
});

const utils = new Utils();

// Intercept requests to set the 'loading' state of a model.
http.interceptors.request.use((config) => {
  if ('loading' in config) {
    store.commit('setLoading', { model: config.loading, status: true });
  }
  return config;
}, (error) => Promise.reject(error));

// Intercept responses to set them to store.
http.interceptors.response.use((resp) => {
  // A request can ask for the response headers (the address gate warns through a header, LST-56).
  if (typeof resp.config.axmOnHeaders === 'function') {
    resp.config.axmOnHeaders(resp.headers || {});
  }

  // Clear the loading state for a model.
  if ('loading' in resp.config) {
    store.commit('setLoading', { model: resp.config.loading, status: false });
  }

  let data = {};
  if (typeof resp.data.data === 'object') {
    if (resp.data.data.constructor === Object) {
      data = { ...resp.data.data };
    } else {
      data = [...resp.data.data];
    }

    // Transform keys to camelCase.
    switch (typeof resp.config.camelCase) {
      case 'function':
        data = utils.camelKeys(data, resp.config.camelCase);
        break;
      case 'boolean':
        if (resp.config.camelCase) {
          data = utils.camelKeys(data);
        }
        break;
      default:
        data = utils.camelKeys(data);
        break;
    }
  } else {
    data = resp.data.data;
  }

  // Store the API response for a model.
  if ('store' in resp.config) {
    store.commit('setModelResponse', { model: resp.config.store, data });
  }

  return data;
}, (err) => {
  // Clear the loading state for a model.
  if ('loading' in err.config) {
    store.commit('setLoading', { model: err.config.loading, status: false });
  }

  let msg = '';
  if (err.response && err.response.data && err.response.data.message) {
    msg = err.response.data.message;
  } else {
    msg = err.toString();
  }

  // A request can switch the toast off for a 409 only (the screen explains that one itself).
  const quiet = err.config.disableToast || (err.config.quietConflict && err.response && err.response.status === 409);
  if (!quiet) {
    Toast.open({
      message: msg,
      type: 'is-danger',
      queue: false,
      position: 'is-top',
      pauseOnHover: true,
    });
  }

  return Promise.reject(err);
});

// API calls accept the following config keys.
// loading: modelName (set's the loading status in the global store: eg: store.loading.lists = true)
// store: modelName (set's the API response in the global store. eg: store.lists: { ... } )

// Health check endpoint that does not throw a toast.
export const getHealth = () => http.get(
  '/api/health',
  { disableToast: true },
);

export const reloadApp = () => http.post('/api/admin/reload');

// Dashboard
export const getDashboardCounts = () => http.get(
  '/api/dashboard/counts',
  { loading: models.dashboard },
);

export const getDashboardCharts = () => http.get(
  '/api/dashboard/charts',
  { loading: models.dashboard },
);

// Subscribers per country (LST-99). Not stored in the lists store: the choices are their own call.
export const getDashboardCountryLists = () => http.get('/api/dashboard/countries/lists', { disableToast: true });
export const getDashboardCountries = (params) => http.get('/api/dashboard/countries', { params, disableToast: true });

// Statistics dashboard (LST-64).
export const getStatsCampaigns = (params) => http.get('/api/stats/campaigns', { params, disableToast: true });
export const getStatsRecipients = (params) => http.get('/api/stats/recipients', { params, disableToast: true });
// The flow chart of one campaign and its comparison group (LST-88).
export const getStatsFlow = (id, params) => http.get(`/api/stats/campaigns/${id}/flow`, { params, disableToast: true });

// Lists.
export const previewDynamicList = (data) => http.post('/api/lists/dynamic/preview', data, {
  disableToast: true,
  camelCase: (keyPath) => !keyPath.startsWith('.sample.*.attribs'),
});

// Draw N people from a list into a new list (LST-23). The preview counts and writes nothing.
export const previewListDraw = (id, data) => http.post(`/api/lists/${id}/draw/preview`, data, { disableToast: true });

export const drawList = (id, data) => http.post(`/api/lists/${id}/draw`, data, { loading: models.lists });

// The draw records of a source list ({ source_id }) or of drawn lists ({ list_id: [ids] }).
export const getListDraws = (params) => http.get('/api/lists/draws', { params, disableToast: true });

// The campaigns that used lists ({ list_id: [ids] }): sent, sending or scheduled, never drafts (LST-63).
export const getListCampaigns = (params) => http.get('/api/lists/campaigns', { params, disableToast: true });

export const getLists = (params) => http.get(
  '/api/lists',
  {
    params: (!params ? { per_page: 'all' } : params),
    loading: models.lists,
    store: models.lists,
  },
);

export const queryLists = (params) => http.get(
  '/api/lists',
  {
    params: (!params ? { per_page: 'all' } : params),
    loading: models.listsFull,
  },
);

// The teams on the lists the user may read, with the number of lists without a team (admins).
export const getListTeams = () => http.get('/api/lists/teams', { disableToast: true });

// Column presets of the subscribers table (LST-17). Anybody reads them; lists:manage_all edits.
export const getColumnPresets = () => http.get('/api/lists/presets', { loading: models.columnPresets });

export const createColumnPreset = (data) => http.post('/api/lists/presets', data, { loading: models.columnPresets });

export const updateColumnPreset = (id, data) => http.put(`/api/lists/presets/${id}`, data, { loading: models.columnPresets });

export const deleteColumnPreset = (id) => http.delete(`/api/lists/presets/${id}`, { loading: models.columnPresets });

export const getTeams = () => http.get('/api/teams', { loading: models.listRoles });

export const createTeam = (data) => http.post('/api/teams', data, { loading: models.listRoles });

export const updateTeam = (data) => http.put(`/api/teams/${data.id}`, data, { loading: models.listRoles });

export const setTeamMembers = (id, userIds) => http.put(
  `/api/teams/${id}/members`,
  { user_ids: userIds },
  { loading: models.listRoles },
);

export const deleteTeam = (id) => http.delete(`/api/teams/${id}`, { loading: models.listRoles });

export const getList = async (id) => http.get(
  `/api/lists/${id}`,
  { loading: models.list },
);

export const createList = (data) => http.post(
  '/api/lists',
  data,
  { loading: models.lists, quietConflict: true },
);

export const updateList = (data) => http.put(
  `/api/lists/${data.id}`,
  data,
  { loading: models.lists, quietConflict: true },
);

export const deleteList = (id) => http.delete(
  `/api/lists/${id}`,
  { loading: models.lists },
);

// The lists a delete by search reaches: the server answers with the ones the delete itself would
// delete (id, name), and the full rows (tags, subscriber counts) are read for those, for the
// delete confirmation.
export const getListsForDelete = async (params) => {
  const hit = await http.get('/api/lists/delete-preview', { params, disableToast: true });
  const ids = new Set(hit.map((l) => l.id));
  const all = await http.get('/api/lists', { params: { per_page: 'all' }, disableToast: true });
  return { results: all.results.filter((l) => ids.has(l.id)) };
};

// The list trash (LST-27).
export const getListTrash = () => http.get('/api/lists/trash', { loading: models.lists });

export const restoreList = (id) => http.post(`/api/lists/trash/${id}/restore`, null, { loading: models.lists });

// The audit log (LST-27).
export const getAudit = (params) => http.get('/api/audit', { params, loading: models.audit, camelCase: false });

export const getAuditUsers = () => http.get('/api/audit/users', { camelCase: false, disableToast: true });

export const deleteLists = (params) => http.delete(
  '/api/lists',
  { params, loading: models.lists },
);

// Subscribers.
export const getSubscribers = async (params) => http.get(
  '/api/subscribers',
  {
    params,
    loading: models.subscribers,
    store: models.subscribers,
    camelCase: (keyPath) => !keyPath.startsWith('.results.*.attribs'),
  },
);

// Bounded key discovery must not overwrite the subscriber list or show error toasts.
export const getSubscriberAttribSample = (params) => http.get(
  '/api/subscribers',
  {
    params,
    disableToast: true,
    camelCase: (keyPath) => !keyPath.startsWith('.results.*.attribs'),
  },
);

// The attribute keys are data: they stay as they are stored (customer_id, not customerId).
export const getSubscriber = async (id) => http.get(
  `/api/subscribers/${id}`,
  { loading: models.subscribers, camelCase: (keyPath) => !keyPath.startsWith('.attribs.') },
);

export const getSubscriberActivity = async (id) => http.get(
  `/api/subscribers/${id}/activity`,
  { loading: models.subscribers },
);

export const getSubscriberBounces = async (id) => http.get(
  `/api/subscribers/${id}/bounces`,
  { loading: models.bounces },
);

export const deleteSubscriberBounces = async (id) => http.delete(
  `/api/subscribers/${id}/bounces`,
  { loading: models.bounces },
);

export const deleteBounce = async (id) => http.delete(
  `/api/bounces/${id}`,
  { loading: models.bounces },
);

export const deleteBounces = async (params) => http.delete(
  '/api/bounces',
  { params, loading: models.bounces },
);

export const blocklistBouncedSubscribers = async () => http.put(
  '/api/bounces/blocklist',
  { loading: models.bounces },
);

// onHeaders gets the response headers: X-Axm-Address-Warn says the address came in with a warning.
export const createSubscriber = (data, onHeaders) => http.post(
  '/api/subscribers',
  data,
  { loading: models.subscribers, disableToast: true, axmOnHeaders: onHeaders },
);

// The subscriber form shows an address-rule refusal under the address field and toasts the
// other errors itself (disableToast).
export const updateSubscriber = (data, onHeaders) => http.put(
  `/api/subscribers/${data.id}`,
  data,
  { loading: models.subscribers, disableToast: true, axmOnHeaders: onHeaders },
);

// Saves only the lists of a subscriber (the profile is left to the server as it is).
export const updateSubscriberLists = (id, data) => http.patch(
  `/api/subscribers/${id}`,
  data,
  { loading: models.subscribers },
);

export const sendSubscriberOptin = (id) => http.post(
  `/api/subscribers/${id}/optin`,
  {},
  { loading: models.subscribers },
);

export const deleteSubscriber = (id) => http.delete(
  `/api/subscribers/${id}`,
  { loading: models.subscribers },
);

export const addSubscribersToLists = (data) => http.put(
  '/api/subscribers/lists',
  data,
  { loading: models.subscribers },
);

export const addSubscribersToListsByQuery = (data) => http.put(
  '/api/subscribers/query/lists',
  data,

  { loading: models.subscribers },
);

export const blocklistSubscribers = (data) => http.put(
  '/api/subscribers/blocklist',
  data,
  { loading: models.subscribers },
);

export const blocklistSubscribersByQuery = (data) => http.put(
  '/api/subscribers/query/blocklist',
  data,
  { loading: models.subscribers },
);

export const deleteSubscribers = (params) => http.delete(
  '/api/subscribers',
  { params, loading: models.subscribers },
);

export const deleteSubscribersByQuery = (data) => http.post(
  '/api/subscribers/query/delete',
  data,
  { loading: models.subscribers },
);

// Subscriber import.
export const importSubscribers = (data) => http.post('/api/import/subscribers', data);

export const getImportStatus = () => http.get('/api/import/subscribers');

export const getImportLogs = (importId) => http.get(
  '/api/import/subscribers/logs',
  { camelCase: false, params: { axm_import_id: importId } },
);

// With an import id only that import is cleared (the server leaves a newer one alone).
export const stopImport = (importId) => http.delete('/api/import/subscribers', importId ? { params: { axm_import_id: importId } } : undefined);

// Bounces.
export const getBounces = async (params) => http.get(
  '/api/bounces',
  { params, loading: models.bounces },
);

// Globally verified campaign reply addresses.
export const getSenderAddresses = () => http.get('/api/sender-addresses');
export const requestSenderAddress = (data) => http.post('/api/sender-addresses', data);
export const deleteSenderAddress = (id) => http.delete(`/api/sender-addresses/${id}`);

// Campaigns.
export const getCampaigns = async (params) => http.get('/api/campaigns', {
  params,
  loading: models.campaigns,
  store: models.campaigns,
  camelCase: (keyPath) => !keyPath.startsWith('.results.*.headers'),
});

export const getCampaign = async (id) => http.get(`/api/campaigns/${id}`, {
  loading: models.campaigns,
  camelCase: (keyPath) => !keyPath.startsWith('.headers'),
});

export const previewRecentExclude = (data, signal) => http.post('/api/campaigns/recent-exclude/preview', data, {
  disableToast: true, signal,
});
export const makeRecentExcludeList = (data) => http.post('/api/campaigns/recent-exclude/list', data, {
  disableToast: true,
});
// Address check (LST-43). Both only read; pending lookups are asked for again by the caller.
export const checkListAddresses = (data, signal) => http.post('/api/lists/address-check', data, {
  disableToast: true, signal,
});
// The answer can hold one entry per row of a large file; its keys need no conversion, and
// converting them takes many seconds.
export const checkImportAddresses = (data, signal) => http.post('/api/subscribers/address-check', data, {
  disableToast: true, signal, camelCase: false,
});
export const getRecentRule = (id, includeCoverage = false) => http.get(`/api/campaigns/${id}/recent-exclude`, {
  params: { include_coverage: includeCoverage || undefined },
});
export const saveRecentRule = (id, data) => http.put(`/api/campaigns/${id}/recent-exclude`, data);
export const getRecentCampaignOption = (id) => http.get(`/api/campaigns/${id}`, { disableToast: true });
export const searchRecentCampaigns = (query, signal) => http.get('/api/campaigns', {
  params: { query, status: ['finished', 'running', 'paused'], no_body: true },
  disableToast: true,
  signal,
});

export const previewCampaignReactionList = (id, data) => http.post(`/api/campaigns/${id}/reaction-list/preview`, data, { disableToast: true });

export const makeCampaignReactionList = (id, data) => http.post(`/api/campaigns/${id}/reaction-list`, data, { disableToast: true });

export const getCampaignFollowup = (id) => http.get(`/api/campaigns/${id}/followup`, { disableToast: true });

export const getCampaignStats = async () => http.get('/api/campaigns/running/stats', {});

export const createCampaign = async (data) => http.post(
  '/api/campaigns',
  data,
  { loading: models.campaigns },
);

export const getCampaignViewCounts = async (params) => http.get(
  '/api/campaigns/analytics/views',
  { params, loading: models.campaigns },
);

export const getCampaignClickCounts = async (params) => http.get(
  '/api/campaigns/analytics/clicks',
  { params, loading: models.campaigns },
);

export const getCampaignBounceCounts = async (params) => http.get(
  '/api/campaigns/analytics/bounces',
  { params, loading: models.campaigns },
);

export const getCampaignLinkCounts = async (params) => http.get(
  '/api/campaigns/analytics/links',
  { params, loading: models.campaigns },
);

export const convertCampaignContent = async (data) => http.post(
  `/api/campaigns/${data.id}/content`,
  data,
  { loading: models.campaigns },
);

// The pre-send tracking check (LST-44). The component shows the error itself.
export const checkCampaignTracking = (id, data) => http.post(
  `/api/campaigns/${id}/tracking-check`,
  data,
  { disableToast: true, timeout: 15000 },
);

export const testCampaign = async (data) => http.post(
  `/api/campaigns/${data.id}/test`,
  data,
  { loading: models.campaigns },
);

export const updateCampaign = async (id, data) => http.put(
  `/api/campaigns/${id}`,
  data,
  { loading: models.campaigns },
);

// updatedAt (LST-48): the campaign's updated_at as the pre-send confirmation showed it,
// unchanged. The server then refuses (409) a campaign that was edited since. Left out, the
// status is changed without that check. options: more of the request's own settings.
// extra: more fields of the request (send_at_passed from the pre-send confirmation, LST-48).
export const changeCampaignStatus = async (id, status, updatedAt, options, extra = {}) => http.put(
  `/api/campaigns/${id}/status`,
  { status, ...(updatedAt ? { updated_at: updatedAt } : {}), ...extra },

  { loading: models.campaigns, ...options },
);

// What the pre-send confirmation shows (LST-48). The window shows its own errors.
export const getCampaignPreflight = (id, options) => http.get(
  `/api/campaigns/${id}/preflight`,
  { disableToast: true, timeout: 60000, ...options },
);

export const updateCampaignArchive = async (id, data) => http.put(
  `/api/campaigns/${id}/archive`,
  data,
  { loading: models.campaigns },
);

// A campaign that is sending or has sent mail is refused with 409 (LST-55): the caller shows
// the reason in a dialog, not a toast.
export const deleteCampaign = async (id) => http.delete(
  `/api/campaigns/${id}`,
  { loading: models.campaigns, disableToast: true },
);

export const deleteCampaigns = (params) => http.delete(
  '/api/campaigns',
  { params, loading: models.campaigns, disableToast: true },
);

// Media.
export const getMedia = async (params) => http.get(
  '/api/media',
  { params, loading: models.media, store: models.media },
);

export const uploadMedia = (data) => http.post(
  '/api/media',
  data,
  { loading: models.media },
);

export const deleteMedia = (id) => http.delete(
  `/api/media/${id}`,
  { loading: models.media },
);

// Templates.
export const createTemplate = async (data) => http.post(
  '/api/templates',
  data,
  { loading: models.templates },
);

export const getTemplates = async () => http.get(
  '/api/templates',
  { loading: models.templates, store: models.templates },
);

export const getTemplate = async (id) => http.get(
  `/api/templates/${id}`,
  { loading: models.templates },
);

export const updateTemplate = async (data) => http.put(
  `/api/templates/${data.id}`,
  data,
  { loading: models.templates },
);

export const makeTemplateDefault = async (id) => http.put(
  `/api/templates/${id}/default`,
  {},
  { loading: models.templates },
);

export const deleteTemplate = async (id) => http.delete(
  `/api/templates/${id}`,
  { loading: models.templates },
);

// Settings.
export const getServerConfig = async () => http.get(
  '/api/config',
  { loading: models.serverConfig, store: models.serverConfig, camelCase: false },
);

export const getSettings = async () => http.get(
  '/api/settings',
  { loading: models.settings, store: models.settings, camelCase: false },
);

export const updateSettings = async (data) => http.put(
  '/api/settings',
  data,
  { loading: models.settings },
);

// The SES tenant switch and default tenant (LST-108) have an API of their own: the general
// settings form never writes them.
export const getSesTenantSettings = async () => http.get(
  '/api/settings-ses-tenant',
  { disableToast: true, camelCase: false },
);

export const updateSesTenantSettings = async (data) => http.put(
  '/api/settings-ses-tenant',
  data,
  { camelCase: false },
);

export const updateSettingsByKey = async (key, data) => http.put(
  `/api/settings/${key}`,
  data,
  { loading: models.settings },
);

export const testSMTP = async (data) => http.post(
  '/api/settings/smtp/test',
  data,
  { loading: models.settings, disableToast: true },
);

export const getLogs = async () => http.get(
  '/api/logs',
  { loading: models.logs, camelCase: false },
);

export const getLang = async (lang) => http.get(
  `/api/lang/${lang}`,
  { loading: models.lang, camelCase: false },
);

export const logout = async () => http.post('/api/logout');

export const deleteGCCampaignAnalytics = async (typ, beforeDate) => http.delete(
  `/api/maintenance/analytics/${typ}`,
  { loading: models.maintenance, params: { before_date: beforeDate } },
);

export const deleteGCSubscribers = async (typ) => http.delete(
  `/api/maintenance/subscribers/${typ}`,
  { loading: models.maintenance },
);

export const deleteGCSubscriptions = async (beforeDate) => http.delete(
  '/api/maintenance/subscriptions/unconfirmed',
  { loading: models.maintenance, params: { before_date: beforeDate } },
);

// Users.
export const getUsers = () => http.get(
  '/api/users',
  {
    loading: models.users,
    store: models.users,
  },
);

export const queryUsers = () => http.get(
  '/api/users',
  {
    loading: models.users,
    store: models.users,
  },
);

export const getUser = async (id) => http.get(
  `/api/users/${id}`,
  { loading: models.users },
);

export const createUser = (data) => http.post(
  '/api/users',
  data,
  { loading: models.users },
);

export const updateUser = (data) => http.put(
  `/api/users/${data.id}`,
  data,
  { loading: models.users },
);

export const deleteUser = (id) => http.delete(
  `/api/users/${id}`,
  { loading: models.users },
);

export const getUserProfile = () => http.get(
  '/api/profile',
  { loading: models.users, store: models.profile },
);

export const updateUserProfile = (data) => http.put(
  '/api/profile',
  data,
  { loading: models.users, store: models.profile },
);

export const getUserRoles = async () => http.get(
  '/api/roles/users',
  { loading: models.userRoles, store: models.userRoles },
);

export const getListRoles = async () => http.get(
  '/api/roles/lists',
  { loading: models.listRoles, store: models.listRoles },
);

export const createUserRole = (data) => http.post(
  '/api/roles/users',
  data,
  { loading: models.userRoles },
);

export const createListRole = (data) => http.post(
  '/api/roles/lists',
  data,
  { loading: models.listRoles },
);

export const updateUserRole = (data) => http.put(
  `/api/roles/users/${data.id}`,
  data,
  { loading: models.userRoles },
);

export const updateListRole = (data) => http.put(
  `/api/roles/lists/${data.id}`,
  data,
  { loading: models.userRoles },
);

export const deleteRole = (id) => http.delete(
  `/api/roles/${id}`,
  { loading: models.userRoles },
);

// TOTP 2FA APIs
export const getTOTPQR = (id) => http.get(
  `/api/users/${id}/twofa/totp`,
  { camelCase: true },
);

export const enableTOTP = (id, data) => http.put(
  `/api/users/${id}/twofa`,
  data,
);

export const disableTOTP = (id, data) => http.delete(
  `/api/users/${id}/twofa`,
  { data },
);
