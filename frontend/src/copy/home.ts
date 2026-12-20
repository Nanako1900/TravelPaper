export const home = {
  title: '我的旅书',
  newBook: '开一本',
  empty: '还没有旅书。开一本，或者让同行人把邀请链接发给你。',
  daysCount: (n: number) => `${n} 天`,
  archived: '已归档',
  loggedOut: {
    lead: '一趟旅行是一本书。',
    body: '行程、账本和能分享的阅读页，几个人一起排，大部分交给自己的 AI 来填。',
    login: '用 Nanako 登录',
  },
  devLogin: {
    heading: '开发模式登录',
    name: '名字',
    submit: '直接登录',
    nameRequired: '写一个名字',
    nameTooLong: '名字最多 20 个字',
  },
  connectAi: {
    title: '连接 AI',
    hint: '让自己的 AI 来开书、排行程、记账。它做的每一步都看得见，也撤得回。',
  },
  logout: '退出登录',
  greeting: (name: string) => `${name}，你好`,
  deleted: {
    heading: '最近删除',
    until: (date: string) => `${date} 前可以恢复`,
    restore: '恢复',
    restoreFor: (title: string) => `恢复《${title}》`,
    restored: '已恢复',
  },
  pendingDeletion: '等同意删除',
}
