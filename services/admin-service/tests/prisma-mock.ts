/** The approvals table in memory: just what approvals.ts asks of it. */
type Row = Record<string, any>;
export const rows: Row[] = [];

const is = (value: any, want: any): boolean =>
  want && typeof want === 'object' && !(want instanceof Date)
    ? (!('in' in want) || want.in.includes(value)) && (!('notIn' in want) || !want.notIn.includes(value)) && (!('lt' in want) || value < want.lt)
    : value === want;
const matches = (row: Row, where: Row): boolean =>
  Object.entries(where).every(([k, v]) => (k === 'OR' ? v.some((w: Row) => matches(row, w)) : is(row[k], v)));

export const prisma = {
  approval: {
    createMany: async ({ data }: any) => {
      for (const d of data) if (!rows.some((r) => r.id === d.id)) rows.push({ status: 'PENDING', decidedBy: null, decidedAt: null, note: null, requestedAt: new Date(), ...d });
    },
    findUnique: async ({ where }: any) => rows.find((r) => matches(r, where)) ?? null,
    findUniqueOrThrow: async ({ where }: any) => rows.find((r) => matches(r, where))!,
    findMany: async ({ where }: any) => rows.filter((r) => matches(r, where)),
    update: async ({ where, data }: any) => Object.assign(rows.find((r) => matches(r, where))!, data),
    updateMany: async ({ where, data }: any) => {
      const hit = rows.filter((r) => matches(r, where));
      hit.forEach((r) => Object.assign(r, data));
      return { count: hit.length };
    },
  },
};
