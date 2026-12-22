<template>
  <form class="card floating" id="send-files" @submit.prevent="send">
    <div class="card-title">
      <h2>{{ t("transfer.title") }}</h2>
    </div>

    <div class="card-content">
      <input
        id="focus-prompt"
        v-model.trim="filter"
        class="input input--block"
        type="search"
        :placeholder="t('transfer.searchUser')"
        :aria-label="t('transfer.searchUser')"
        @keydown.enter.prevent
      />

      <div
        class="recipients"
        role="radiogroup"
        :aria-label="t('settings.users')"
      >
        <label
          v-for="user in filtered"
          :key="user.id"
          :class="{ selected: user.id === recipient }"
        >
          <input
            v-model="recipient"
            type="radio"
            name="recipient"
            :value="user.id"
          />
          <i class="material-icons">account_circle</i>
          <span>{{ user.username }}</span>
        </label>
        <p v-if="!loading && filtered.length === 0">
          {{ t("transfer.noUsers") }}
        </p>
      </div>

      <ul class="attachments">
        <li v-for="(item, index) in stored" :key="item.path">
          <i class="material-icons">{{
            item.isDir ? "folder" : "insert_drive_file"
          }}</i>
          <span :title="item.name">{{ item.name }}</span>
          <button
            type="button"
            class="action"
            :disabled="sending"
            :aria-label="t('buttons.clear')"
            :title="t('buttons.clear')"
            @click="stored.splice(index, 1)"
          >
            <i class="material-icons">close</i>
          </button>
        </li>
        <li v-for="(file, index) in uploads" :key="index">
          <i class="material-icons">file_upload</i>
          <span :title="file.name">{{ file.name }}</span>
          <button
            type="button"
            class="action"
            :disabled="sending"
            :aria-label="t('buttons.clear')"
            :title="t('buttons.clear')"
            @click="uploads.splice(index, 1)"
          >
            <i class="material-icons">close</i>
          </button>
        </li>
      </ul>

      <input
        ref="fileInput"
        type="file"
        multiple
        style="display: none"
        @change="addFiles"
      />
      <button
        type="button"
        class="button button--flat"
        :disabled="sending"
        @click="fileInput?.click()"
      >
        {{ t("transfer.addFiles") }}
      </button>

      <textarea
        v-model="message"
        class="input input--block"
        rows="2"
        maxlength="1000"
        :placeholder="t('transfer.message')"
        :aria-label="t('transfer.message')"
      ></textarea>
    </div>

    <div class="card-action">
      <button
        type="button"
        class="button button--flat button--grey"
        @click="layoutStore.closeHovers"
      >
        {{ t("buttons.cancel") }}
      </button>
      <button type="submit" class="button button--flat" :disabled="!canSend">
        {{ sending ? t("transfer.sending") : t("transfer.send") }}
      </button>
    </div>
  </form>
</template>

<script setup lang="ts">
import { computed, inject, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { transfers as api } from "@/api";
import { useFileStore } from "@/stores/file";
import { useLayoutStore } from "@/stores/layout";

const { t } = useI18n();
const fileStore = useFileStore();
const layoutStore = useLayoutStore();
const $showError = inject<IToastError>("$showError")!;
const $showSuccess = inject<IToastSuccess>("$showSuccess")!;

const users = ref<TransferRecipient[]>([]);
const loading = ref(true);
const filter = ref("");
const recipient = ref<number | null>(null);
const message = ref("");
const sending = ref(false);
const fileInput = ref<HTMLInputElement | null>(null);

// Files already on the server, and files picked from the computer.
const stored = ref<ResourceItem[]>(
  fileStore.isListing
    ? fileStore.selected.map((index) => fileStore.req!.items[index])
    : []
);
const uploads = ref<File[]>([]);

const filtered = computed(() =>
  users.value.filter((user) =>
    user.username.toLowerCase().includes(filter.value.toLowerCase())
  )
);

// Only a recipient that is on screen counts, so that nothing is ever sent to
// somebody hidden by the filter.
const target = computed(() =>
  filtered.value.find((user) => user.id === recipient.value)
);

const canSend = computed(
  () =>
    !sending.value &&
    target.value !== undefined &&
    stored.value.length + uploads.value.length > 0
);

const addFiles = () => {
  uploads.value.push(...Array.from(fileInput.value?.files ?? []));
  // Allow picking the same file again after removing it.
  if (fileInput.value) fileInput.value.value = "";
};

const send = async () => {
  if (!canSend.value) return;

  const { id, username } = target.value!;
  const prompt = layoutStore.currentPrompt;
  sending.value = true;
  try {
    await api.send(
      id,
      stored.value.map((item) => item.path),
      uploads.value,
      message.value
    );
    $showSuccess(t("transfer.sent", { name: username }));
    // It may have been closed, or replaced by another one, in the meantime.
    if (layoutStore.currentPrompt === prompt) layoutStore.closeHovers();
  } catch (e: any) {
    $showError(e);
  } finally {
    sending.value = false;
  }
};

onMounted(async () => {
  try {
    users.value = await api.recipients();
  } catch (e: any) {
    $showError(e);
  } finally {
    loading.value = false;
  }
});
</script>
