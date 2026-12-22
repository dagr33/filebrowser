<template>
  <div class="card floating" id="inbox">
    <div class="card-title">
      <h2>{{ t("transfer.inbox") }}</h2>
    </div>

    <div class="card-content">
      <p v-if="inboxStore.transfers.length === 0">
        {{ t("transfer.empty") }}
      </p>
      <button
        v-for="transfer in inboxStore.transfers"
        :key="transfer.id"
        class="inbox-item"
        :class="{ unread: !transfer.read }"
        @click="open(transfer)"
      >
        <transfer-item :transfer="transfer" />
      </button>
    </div>

    <div class="card-action">
      <button
        id="focus-prompt"
        class="button button--flat"
        @click="layoutStore.closeHovers"
      >
        {{ t("buttons.close") }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { inject } from "vue";
import { useI18n } from "vue-i18n";
import { useInboxStore } from "@/stores/inbox";
import { useLayoutStore } from "@/stores/layout";
import { useOpenTransfer } from "@/utils/transfer";
import TransferItem from "@/components/TransferItem.vue";

const { t } = useI18n();
const inboxStore = useInboxStore();
const layoutStore = useLayoutStore();
const openTransfer = useOpenTransfer();
const $showError = inject<IToastError>("$showError")!;

const open = (transfer: Transfer) => {
  inboxStore.markRead([transfer]).catch($showError);
  layoutStore.closeHovers();
  openTransfer(transfer);
};
</script>
