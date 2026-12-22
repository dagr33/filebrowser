import { useRoute, useRouter } from "vue-router";
import { useFileStore } from "@/stores/file";

// Returns a function that shows the files of a transfer in the listing.
export function useOpenTransfer() {
  const route = useRoute();
  const router = useRouter();
  const fileStore = useFileStore();

  return (transfer: Transfer) => {
    const path = "/files/Received/";
    fileStore.preselect = transfer.files[0]?.path ?? null;

    if (route.path === path) {
      fileStore.reload = true;
    } else {
      router.push({ path });
    }
  };
}
