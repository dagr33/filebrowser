import { defineStore } from "pinia";
import { transfers as api } from "@/api";
import { useAuthStore } from "@/stores/auth";

export const useInboxStore = defineStore("inbox", {
  state: (): {
    userId: number | null;
    transfers: Transfer[];
  } => ({
    userId: null,
    transfers: [],
  }),
  getters: {
    unread: (state) => state.transfers.filter((transfer) => !transfer.read),
  },
  actions: {
    // Fetches the messages, and returns the ones that were not known yet.
    async refresh(): Promise<Transfer[]> {
      const userId = useAuthStore().user?.id ?? null;
      if (userId !== this.userId) {
        this.userId = userId;
        this.transfers = [];
      }
      if (userId === null) return [];

      const transfers = await api.list();

      // The session may have changed while waiting for the answer.
      if (userId !== (useAuthStore().user?.id ?? null)) return [];

      const known = new Map(this.transfers.map((t) => [t.id, t]));
      // Something read here stays read, even if this answer predates it.
      transfers.forEach((t) => (t.read = t.read || !!known.get(t.id)?.read));
      this.transfers = transfers;

      return transfers.filter((t) => !known.has(t.id));
    },
    async markRead(transfers: Transfer[]) {
      const ids = transfers.filter((t) => !t.read).map((t) => t.id);
      if (ids.length === 0) return;

      this.transfers.forEach((t) => {
        if (ids.includes(t.id)) t.read = true;
      });
      await api.markRead(ids);
    },
  },
});
