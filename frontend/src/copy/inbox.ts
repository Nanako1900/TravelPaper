/** 待整理 (/b/:bookId/inbox), product design §8.1–§8.2. */
export const inbox = {
  title: '待整理',
  eyebrow: '只有你能看到',
  intro: '路上拍的小票、存下的订单截图，先放这里，晚点再整理。',
  empty: '这里放你拍的小票和订单截图。拍了就走，之后再整理成账、预订或日程。',
  aiLine: '连上 AI 的话，可以直接对它说："把待整理里的小票都记了"。',
  connectAi: '连接 AI',
  count: (n: number) => `${n} 张`,
  more: '再看更多',
  /**
   * 提醒 kind `inbox_pending` (GET /me/attention, target `attachment`): the
   * server sends one per file waiting in my 待整理; lib/attention merges a
   * book's into one line and words it with this.
   */
  attention: (n: number) => (n > 1 ? `待整理里有 ${n} 个文件等你归档` : '待整理里有一个文件等你归档'),
  item: (name: string, when: string) => `${name}，${when}`,
  sheet: {
    title: '这一张',
    fileTo: '归到…',
    newExpense: '记成一笔账',
    delete: '删掉',
    readOnly: '这本书已归档，只能看。',
    viewLarge: '看大图',
    theirs: (where: string) => `现在：${where}`,
    stillInbox: '还在待整理',
    filedAway: '已经归到别处了',
  },
  picker: {
    title: '归到哪里',
    kind: '归到',
    kinds: { expense: '一笔账', booking: '预订', item: '日程' },
    search: '搜一下',
    searchHint: '按名字、说明或日期找',
    none: '没找到。',
    noneYet: '这本书里还没有这一类。',
    loading: '正在加载',
    more: (n: number) => `还有 ${n} 条，搜一下缩小范围`,
    pick: (label: string) => `归到 ${label}`,
    noDescription: '没写说明',
    bookingStatus: { todo: '待订', booked: '已订', dropped: '不订了' } as Record<string, string>,
  },
  toast: {
    filed: '已归好',
    recorded: '已记一笔，小票也挂上了',
    fileFailed: '账记上了，小票没挂上，再试一次。',
  },
}
