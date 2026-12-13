// Route names the router and the shell (App.vue) both need, kept apart from
// the router itself so the shell can read them without creating one.

// The pages a signed-out visitor can open. The shell treats them as signed
// out too: no tab bar, no request for the player's groups.
export const PUBLIC_PAGES = ['Login', 'Signup', 'VerifyEmail', 'ForgotPassword', 'ResetPassword'];

// The pages that show one group's data. A player in no group has nothing to
// show there, and their requests would fail: they go to /welcome instead.
export const GROUP_PAGES = ['MatchesAndStandings', 'Rankings', 'Predictions', 'Chat', 'NewMatch'];
