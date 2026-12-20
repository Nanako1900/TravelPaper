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
      subway: '地铁',
      jr: 'JR',
      shinkansen: '新干线',
      bus: '巴士',
      taxi: '出租车',
      other: '其他',
    },
    minutes: (n: number) => `约 ${n} 分钟`,
    view: '看这一段',
    perPerson: '每人',
  },
  emptyDefault: '这里还空着。',
  avatarLabel: (name: string, claimed: boolean) => (claimed ? name : `${name}（还没登录）`),
  moreMembers: (n: number) => `还有 ${n} 位`,
}
