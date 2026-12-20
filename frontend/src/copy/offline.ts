/** Working without a network (README "Offline"): the app shell, pages kept on the phone, 记一笔 kept for later. */
export const offline = {
  /** A page (or block) whose data was never loaded on this phone. */
  notSaved: '这一页还没存到手机里，连上网络后会自动加载。',
  /** Any write but 记一笔, tried without a network. */
  needsNetwork: '没有网络，这一步需要联网。',
  logout: {
    warn: (n: number) => `还有 ${n} 笔账没同步，退出后会丢失。`,
    confirm: '仍然退出',
    cancel: '先不退出',
  },
  /** On the login entry, when this phone keeps someone's unsent expenses. */
  loggedOutPending: '这台手机上有没同步的账，原来的人登录后会自动发出。',
}
