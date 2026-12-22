<template>
  <div class="inbox-popup" role="status" aria-live="polite">
    <div v-for="transfer in visible" :key="transfer.id" class="card">
      <div class="card-title">
        <h2>{{ t("transfer.received") }}</h2>
      </div>
      <div class="card-content">
        <transfer-item :transfer="transfer" />
      </div>
      <div class="card-action">
        <button
          class="button button--flat button--grey"
          @click="dismiss(transfer)"
        >
          {{ t("buttons.close") }}
        </button>
        <button class="button button--flat" @click="open(transfer)">
          {{ t("transfer.open") }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, onMounted, onUnmounted, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";
import { useAuthStore } from "@/stores/auth";
import { useFileStore } from "@/stores/file";
import { useInboxStore } from "@/stores/inbox";
import { useOpenTransfer } from "@/utils/transfer";
import TransferItem from "@/components/TransferItem.vue";

const POLL_INTERVAL = 5000;
const MAX_VISIBLE = 3;

const { t } = useI18n();
const route = useRoute();
const authStore = useAuthStore();
const fileStore = useFileStore();
const inboxStore = useInboxStore();
const openTransfer = useOpenTransfer();
const $showError = inject<IToastError>("$showError")!;

const visible = computed(() => inboxStore.unread.slice(0, MAX_VISIBLE));

let timer: number | undefined;
let polling = false;

const poll = async () => {
  if (polling || document.hidden) return;

  polling = true;
  try {
    const added = await inboxStore.refresh();
    const inReceived = /^\/files\/Received\/?$/.test(route.path);
    if (added.some((t) => !t.read) && inReceived && fileStore.isListing) {
      fileStore.reload = true;
    }
  } catch {
    // The server may be temporarily unreachable: just try again later.
  } finally {
    polling = false;
  }
};

const dismiss = async (transfer: Transfer) => {
  try {
    await inboxStore.markRead([transfer]);
  } catch (e: any) {
    $showError(e);
  }
};

const open = (transfer: Transfer) => {
  dismiss(transfer);
  openTransfer(transfer);
};

watch(() => authStore.user?.id, poll);

onMounted(() => {
  poll();
  timer = window.setInterval(poll, POLL_INTERVAL);
  document.addEventListener("visibilitychange", poll);
});

onUnmounted(() => {
  window.clearInterval(timer);
  document.removeEventListener("visibilitychange", poll);
});
</script>
