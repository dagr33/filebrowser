<template>
  <div class="transfer">
    <p class="transfer-from">
      <i class="material-icons">account_circle</i>
      <span>{{ t("transfer.from", { name: transfer.from }) }}</span>
      <small>{{ dayjs.unix(transfer.created).fromNow() }}</small>
    </p>
    <p v-if="transfer.message" class="transfer-message">
      {{ transfer.message }}
    </p>
    <ul>
      <li v-for="file in transfer.files.slice(0, limit)" :key="file.path">
        <i class="material-icons">{{
          file.isDir ? "folder" : "insert_drive_file"
        }}</i>
        <span :title="file.name">{{ file.name }}</span>
        <small>{{ filesize(file.size) }}</small>
      </li>
      <li v-if="transfer.files.length > limit">
        {{ t("transfer.more", { count: transfer.files.length - limit }) }}
      </li>
    </ul>
  </div>
</template>

<script setup lang="ts">
import dayjs from "dayjs";
import { filesize } from "@/utils";
import { useI18n } from "vue-i18n";

const { t } = useI18n();
const limit = 5;

defineProps<{ transfer: Transfer }>();
</script>
