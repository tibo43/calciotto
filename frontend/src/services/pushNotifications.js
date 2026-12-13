// Turning push notifications on and off for this device, for Profile.vue's
// "Notifications" card. The backend decides what is sent and when
// (app/internal/services/notifications.go); public/sw.js shows them.
//
// Every function takes the window so the tests can hand in a fake one.

import { t } from '@/i18n';
import { getPushPublicKey, savePushSubscription, deletePushSubscription, sendPushTest, getToken, playerIdOfToken } from '@/services/api';
import { isIos, isStandalone } from '@/services/pwaInstall';

// The hidden-feature key (GET /players/me/features) that shows the card.
// Must match the backend's models.FeaturePushNotifications.
export const PUSH_FEATURE = 'push-notifications';

export const PUSH_STATE = {
  // No service worker or Push API: an old browser, the dev server (the
  // worker is only registered in production builds), or the visual tests.
  UNSUPPORTED: 'unsupported',
  // Not running as the installed app. Notifications are only offered there,
  // on every platform (an iPhone has no choice anyway: Safari tabs have no
  // push at all), so they behave the same everywhere and arrive as the app.
  NEEDS_INSTALL: 'needs-install',
  // The user refused, or blocked Agoran in the phone's settings. Only
  // they can undo it, there; the page cannot ask again.
  DENIED: 'denied',
  OFF: 'off',
  ON: 'on'
};

// VAPID public keys travel as base64url; the Push API wants the raw bytes.
export function urlBase64ToUint8Array(base64) {
  const padded = (base64 + '='.repeat((4 - (base64.length % 4)) % 4)).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(padded);
  return Uint8Array.from(raw, (char) => char.charCodeAt(0));
}

async function registrationOf(win) {
  if (!win.navigator.serviceWorker) return undefined;
  // getRegistration rather than `.ready`, which never settles when no worker
  // is registered (the dev server) and would leave the card loading forever.
  return win.navigator.serviceWorker.getRegistration();
}

export async function getPushState(win = window) {
  if (isIos(win.navigator) && !isStandalone(win)) {
    return PUSH_STATE.NEEDS_INSTALL;
  }
  if (!('PushManager' in win) || !('Notification' in win)) {
    return PUSH_STATE.UNSUPPORTED;
  }
  const registration = await registrationOf(win);
  if (!registration) {
    return PUSH_STATE.UNSUPPORTED;
  }
  if (win.Notification.permission === 'denied') {
    return PUSH_STATE.DENIED;
  }
  // A subscription made in the installed app is shared with the browser on
  // Android and desktop, so a tab can be "on" too: it is reported as such,
  // so the player can still turn it off from there. Only turning on is kept
  // for the installed app.
  if (await registration.pushManager.getSubscription()) {
    return PUSH_STATE.ON;
  }
  return isStandalone(win) ? PUSH_STATE.OFF : PUSH_STATE.NEEDS_INSTALL;
}

// --- Keeping a device subscribed ------------------------------------------
// Chrome can drop a subscription on its own (the push service then answers
// the backend's next send with 410 and the row is deleted), and nothing tells
// the page: Chrome does not fire `pushsubscriptionchange`. The player only
// finds out when the switch reads "off" days later. So the app remembers, on
// this device, that the player turned notifications on (WANTED_KEY), and on
// each signed-in page load puts a lost subscription back, as long as the
// permission is still granted (subscribing again then needs no click). A
// permission Chrome took back can't be restored without the player: the
// switch shows "off" and turning it on asks again.
//
// The flag holds the id of the player who turned them on ('on' when written
// before that, or with no readable token): only that player gets them put
// back, so another account signing in on the device never receives them. It
// only goes away when the app itself turns notifications off (the switch,
// logout, the uninstalled-app check), so a player who turned them off is
// never subscribed again behind their back. A session that ends on its own
// (expired) drops the subscription but keeps the flag, so the same player
// signing in again gets them back without a click.
const WANTED_KEY = 'calciotto-push-wanted';
const LEGACY_WANTED = 'on';
// Re-sending a subscription that is still there is a write per page load;
// once a day is enough to repair a backend row lost some other way.
const SYNCED_KEY = 'calciotto-push-synced-at';
const RESYNC_INTERVAL_MS = 24 * 60 * 60 * 1000;

function readStorage(win, key) {
  try {
    return win.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStorage(win, key, value) {
  try {
    if (value === null) win.localStorage.removeItem(key);
    else win.localStorage.setItem(key, value);
  } catch {
    // Private mode or blocked storage: restoring just stays inactive.
  }
}

const currentPlayer = () => playerIdOfToken(getToken());

// `owner`: the player id to remember, or null to forget.
function rememberWanted(win, owner) {
  writeStorage(win, WANTED_KEY, owner || null);
  if (!owner) writeStorage(win, SYNCED_KEY, null);
}

function wantedBy(win, player) {
  const owner = readStorage(win, WANTED_KEY);
  return owner === LEGACY_WANTED || (Boolean(player) && owner === player);
}

async function save(win, subscription, reason) {
  await savePushSubscription({ ...subscription.toJSON(), reason });
  writeStorage(win, SYNCED_KEY, String(Date.now()));
}

// Called on a signed-in page load (App.vue), after the uninstalled-app check.
// Resolves to 'restored' when it subscribed this device again, 'resynced'
// when it re-sent a subscription that was still there, else null. Never
// throws: it must not get in the way of the page.
export async function restorePushSubscription(win = window) {
  try {
    if (!('PushManager' in win) || !('Notification' in win)) return null;
    const registration = await registrationOf(win);
    if (!registration) return null;
    const subscription = await registration.pushManager.getSubscription();
    if (subscription) {
      // Subscribed before this flag existed: it was turned on, so remember it.
      rememberWanted(win, currentPlayer() || LEGACY_WANTED);
      const syncedAt = Number(readStorage(win, SYNCED_KEY));
      if (syncedAt && Date.now() - syncedAt < RESYNC_INTERVAL_MS) return null;
      await save(win, subscription, 'resync');
      return 'resynced';
    }
    if (!wantedBy(win, currentPlayer()) || win.Notification.permission !== 'granted') {
      return null;
    }
    const publicKey = await getPushPublicKey();
    if (!publicKey) return null;
    const restored = await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(publicKey)
    });
    await save(win, restored, 'restore');
    return 'restored';
  } catch (error) {
    console.error('Could not restore the push subscription:', error);
    return null;
  }
}

// The page-load checks, once per page load and in this order: the
// uninstalled-app check first, so a device it just turned off isn't
// subscribed again; then, signed in, a lost subscription is put back. Shared
// by App.vue and the profile, so the switch waits for a restore in progress
// instead of reading "off" meanwhile. Never throws.
//
// The restore runs once per player and page load: signing in without a
// reload (the login page, then the app) calls this again, so a player whose
// session had expired gets their notifications back right after signing in.
let uninstallCheck;
let restoreCheck;
let restoreFor;
export function checkPushOnLoad(signedIn, win = window) {
  if (!uninstallCheck) uninstallCheck = stopPushIfAppUninstalled(win).catch(() => false);
  if (!signedIn) return uninstallCheck.then(() => undefined);
  const player = currentPlayer();
  if (!restoreCheck || restoreFor !== player) {
    restoreFor = player;
    restoreCheck = uninstallCheck.then(async (stopped) => {
      if (!stopped) await restorePushSubscription(win);
    });
  }
  return restoreCheck;
}

// Tests only: forget the checks already run on this "page load".
export function resetPushLoadCheck() {
  uninstallCheck = undefined;
  restoreCheck = undefined;
  restoreFor = undefined;
}

// Must run from a click: browsers only show the permission prompt for a user
// gesture (iOS refuses it otherwise).
export async function enablePush(win = window) {
  const permission = await win.Notification.requestPermission();
  if (permission !== 'granted') {
    return permission === 'denied' ? PUSH_STATE.DENIED : PUSH_STATE.OFF;
  }
  const publicKey = await getPushPublicKey();
  if (!publicKey) {
    throw new Error(t('profile.notifications.unavailable'));
  }
  const registration = await registrationOf(win);
  const subscription = await registration.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: urlBase64ToUint8Array(publicKey)
  });
  await save(win, subscription, 'enable');
  rememberWanted(win, currentPlayer() || LEGACY_WANTED);
  return PUSH_STATE.ON;
}

// PUSH_TEST_FEATURE shows "Send a test notification" on the Notifications
// page (models.FeaturePushTest, hidden).
export const PUSH_TEST_FEATURE = 'push-test';

// Sends a test notification to this device only. null when the browser
// holds no subscription; otherwise the push service's answer
// ({ service, status }). Throws what the API answered.
export async function sendTestToThisDevice(win = window) {
  const registration = await registrationOf(win);
  const subscription = registration && await registration.pushManager.getSubscription();
  if (!subscription) return null;
  return sendPushTest(subscription.endpoint);
}

// The backend first, then the browser: if the request fails, the device is
// still subscribed and the card still says so, rather than the backend
// keeping a subscription the device has thrown away.
export async function disablePush(win = window) {
  rememberWanted(win, null);
  const registration = await registrationOf(win);
  const subscription = registration && await registration.pushManager.getSubscription();
  if (subscription) {
    await deletePushSubscription(subscription.endpoint);
    await subscription.unsubscribe();
  }
  return PUSH_STATE.OFF;
}

// Drops this browser's subscription without telling the backend: for when
// that isn't possible (no session any more, no network). The push service
// then answers the backend's next send with "gone", and the backend deletes
// its row on its own (NotificationService.send). Never throws.
// `keepFor`: an expired session's player. If notifications were on, the flag
// is kept for that player only, so they come back when that player signs in
// again (restorePushSubscription) and never for another account.
export async function forgetPushOnThisBrowser(win = window, { keepFor = '' } = {}) {
  if (keepFor && readStorage(win, WANTED_KEY)) {
    writeStorage(win, WANTED_KEY, keepFor);
    writeStorage(win, SYNCED_KEY, null);
  } else {
    rememberWanted(win, null);
  }
  try {
    const registration = await registrationOf(win);
    const subscription = registration && await registration.pushManager.getSubscription();
    if (subscription) {
      await subscription.unsubscribe();
    }
  } catch (error) {
    console.error('Could not drop the push subscription:', error);
  }
}

// On logout: this device must stop receiving the account's notifications.
// The backend is told when it can be; the browser side is dropped in every
// case, so a failed request (offline) can't leave the device subscribed.
// Never throws, since logging out must not depend on it.
export async function disablePushOnLogout(win = window) {
  try {
    await disablePush(win);
  } catch (error) {
    console.error('Could not turn notifications off on logout:', error);
    await forgetPushOnThisBrowser(win);
  }
}

// --- The app was uninstalled ------------------------------------------------
// On Android the subscription belongs to Chrome, not to the installed app, so
// uninstalling the app doesn't stop the notifications, and no event tells a
// site it was uninstalled. What Chrome can do is answer "is Agoran
// installed?" (navigator.getInstalledRelatedApps, with the manifest listing
// the app as its own related application). That only runs when the site is
// opened, so this catches a player who uninstalls and comes back in a tab;
// one who never comes back keeps receiving them through Chrome.
//
// The answer is only trusted once it has been seen to work on this device:
// opened as the installed app, the check must say "installed", and that is
// recorded. Without that proof (another browser, a version that doesn't
// support it), an empty answer could just mean "can't tell", and turning
// notifications off on a guess would be worse than leaving them on.
const DETECTION_KEY = 'calciotto-installed-app-detection';

async function relatedAppInstalled(win) {
  if (typeof win.navigator.getInstalledRelatedApps !== 'function') {
    return null;
  }
  try {
    const apps = await win.navigator.getInstalledRelatedApps();
    return Array.isArray(apps) ? apps.length > 0 : null;
  } catch {
    return null;
  }
}

function detectionProven(win) {
  try {
    return win.localStorage.getItem(DETECTION_KEY) === 'works';
  } catch {
    return false;
  }
}

function recordDetectionWorks(win) {
  try {
    win.localStorage.setItem(DETECTION_KEY, 'works');
  } catch {
    // Private mode or blocked storage: the check just stays inactive.
  }
}

// Called once per page load (App.vue). Resolves to true when it turned
// notifications off because the app is no longer installed.
export async function stopPushIfAppUninstalled(win = window) {
  const installed = await relatedAppInstalled(win);
  if (installed === null) {
    return false;
  }
  if (isStandalone(win)) {
    if (installed) {
      recordDetectionWorks(win);
    }
    return false;
  }
  if (installed || !detectionProven(win)) {
    return false;
  }
  const registration = await registrationOf(win);
  const subscription = registration && await registration.pushManager.getSubscription();
  if (!subscription) {
    return false;
  }
  await disablePushOnLogout(win);
  return true;
}
