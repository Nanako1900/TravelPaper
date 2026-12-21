/** Words inside shared UI components (src/components/ui). */
export const ui = {
  note: { more: '展开全文', less: '收起' },
  /** The toast while an undo is on the way; the result toast replaces it. */
  undoing: '正在撤回…',
  retrying: '正在重试…',
  sheetClose: '关闭面板',
  /** A date field's text, the same whatever the phone's language: "2026年12月20日 周日". */
  dateFull: (y: number, m: number, d: number, weekday: string) => `${y}年${m}月${d}日 ${weekday}`,
  dateEmpty: '选日期',
  dateStripLabel: '选择日期',
  diff: {
    add: '+ 新增',
    remove: '− 删除',
    modify: '~ 修改',
    move: '↕ 移动',
    contextSeparator: ' · ',
    restore: '恢复',
    arrow: '→',
    colon: '：',
    by: (who: string, viaAi: boolean) => (viaAi ? `${who} · 经 AI` : who),
  },
  leg: {
    modes: {
      walk: '步行',
      metro: '地铁',
      train: '火车',
      high_speed_rail: '高铁',
      bus: '巴士',
      tram: '有轨电车',
      taxi: '出租车',
      car: '汽车',
      ferry: '渡轮',
      flight: '飞机',
      bike: '骑行',
      other: '其他',
    },
    minutes: (n: number) => `约 ${n} 分钟`,
    view: '看这一段',
    perPerson: '每人',
  },
  emptyDefault: '这里还空着。',
  /** Pull down at the top of a page (home-screen app only). */
  pull: { pull: '下拉刷新', release: '松开刷新', refreshing: '正在刷新…' },
  /**
   * Shown while answers kept on this device from last time are on screen
   * (README "Local cache"): being fetched again, or the fetch did not get through.
   */
  freshness: {
    refreshing: (age: string) => `正在更新 · 先显示${age}的内容`,
    offline: (age: string) => `没连上网络 · 显示的是${age}的内容`,
    retry: '重试',
    justNow: '刚才',
    minutes: (n: number) => ` ${n} 分钟前`,
    hours: (n: number) => ` ${n} 小时前`,
    days: (n: number) => ` ${n} 天前`,
  },
  /** The line at the top while the next page's code is on the way. */
  navigating: '正在打开…',
  /** A link someone else should get: the system share sheet where there is one, and copy. */
  shareLink: {
    share: '分享…',
    copy: '复制链接',
    copied: '链接已复制。',
    failed: '没能复制。长按上面的链接，选「全选」再拷贝。',
  },
  /** Anything that broke while drawing a page (e.g. a new version replaced the old files). */
  appError: {
    title: '这一页没能打开',
    body: '可能是刚更新过，或者网络断了一下。重新加载通常就好。',
    reload: '重新加载',
    home: '回到我的旅书',
  },
  avatarLabel: (name: string, claimed: boolean) => (claimed ? name : `${name}（还没登录）`),
  moreMembers: (n: number) => `还有 ${n} 位`,
}
