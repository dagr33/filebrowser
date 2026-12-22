<template>
  <div id="login" :class="{ recaptcha: recaptcha }">
    <form @submit="submit" novalidate>
      <img :src="logoURL" alt="File Browser" />
      <h1>{{ name }}</h1>

      <div
        v-if="signup"
        class="login-tabs"
        role="tablist"
        :aria-label="t('login.chooseMode')"
      >
        <button
          type="button"
          role="tab"
          :aria-selected="!createMode"
          :class="{ active: !createMode }"
          @click="setMode(false)"
        >
          {{ t("login.submit") }}
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="createMode"
          :class="{ active: createMode }"
          @click="setMode(true)"
        >
          {{ t("login.createAnAccount") }}
        </button>
      </div>

      <p v-if="reason != null" class="logout-message">
        {{ t(`login.logout_reasons.${reason}`) }}
      </p>
      <div v-if="error !== ''" class="wrong" role="alert">{{ error }}</div>

      <label class="login-label" for="login-username">
        {{ t("login.username") }}
      </label>
      <input
        id="login-username"
        autofocus
        class="input input--block"
        type="text"
        autocapitalize="off"
        autocomplete="username"
        spellcheck="false"
        required
        v-model.trim="username"
        :placeholder="t('login.usernamePlaceholder')"
      />

      <label class="login-label" for="login-password">
        {{ t("login.password") }}
      </label>
      <div class="login-password">
        <input
          id="login-password"
          class="input input--block"
          :type="showPassword ? 'text' : 'password'"
          :autocomplete="createMode ? 'new-password' : 'current-password'"
          required
          v-model="password"
          :placeholder="t('login.passwordPlaceholder')"
        />
        <button
          type="button"
          class="login-reveal"
          :aria-label="
            showPassword ? t('login.hidePassword') : t('login.showPassword')
          "
          :title="
            showPassword ? t('login.hidePassword') : t('login.showPassword')
          "
          @click="showPassword = !showPassword"
        >
          <i class="material-icons">{{
            showPassword ? "visibility_off" : "visibility"
          }}</i>
        </button>
      </div>

      <template v-if="createMode">
        <p
          v-if="minimumPasswordLength > 0"
          class="login-hint"
          :class="{ ok: passwordLongEnough }"
        >
          <i class="material-icons">{{
            passwordLongEnough ? "check_circle" : "info"
          }}</i>
          {{ t("login.passwordTooShort", { min: minimumPasswordLength }) }}
        </p>

        <label class="login-label" for="login-password-confirm">
          {{ t("login.passwordConfirm") }}
        </label>
        <input
          id="login-password-confirm"
          class="input input--block"
          :type="showPassword ? 'text' : 'password'"
          autocomplete="new-password"
          required
          v-model="passwordConfirm"
          :placeholder="t('login.passwordConfirmPlaceholder')"
        />
        <p
          v-if="passwordConfirm !== ''"
          class="login-hint"
          :class="{ ok: passwordsMatch, bad: !passwordsMatch }"
        >
          <i class="material-icons">{{
            passwordsMatch ? "check_circle" : "error"
          }}</i>
          {{
            passwordsMatch
              ? t("login.passwordsMatch")
              : t("login.passwordsDontMatch")
          }}
        </p>
      </template>

      <div v-if="recaptcha" id="recaptcha"></div>
      <button
        class="button button--block"
        type="submit"
        :disabled="loading || !canSubmit"
      >
        {{
          loading
            ? t("login.pleaseWait")
            : createMode
              ? t("login.signup")
              : t("login.submit")
        }}
      </button>

      <p v-if="signup" class="login-switch">
        {{ createMode ? t("login.haveAccount") : t("login.noAccount") }}
        <a href="#" @click.prevent="setMode(!createMode)">
          {{
            createMode ? t("login.loginInstead") : t("login.createAnAccount")
          }}
        </a>
      </p>
    </form>
  </div>
</template>

<script setup lang="ts">
import { StatusError } from "@/api/utils";
import * as auth from "@/utils/auth";
import {
  name,
  logoURL,
  minimumPasswordLength,
  recaptcha,
  recaptchaKey,
  signup,
} from "@/utils/constants";
import { computed, inject, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

// Define refs
const createMode = ref<boolean>(false);
const error = ref<string>("");
const username = ref<string>("");
const password = ref<string>("");
const passwordConfirm = ref<string>("");
const showPassword = ref<boolean>(false);
const loading = ref<boolean>(false);

const route = useRoute();
const router = useRouter();
const { t } = useI18n({});
// Define functions
const setMode = (create: boolean) => {
  createMode.value = create;
  error.value = "";
  passwordConfirm.value = "";
};

// The server counts bytes, so measure the UTF-8 length to match it.
const passwordLongEnough = computed(
  () => new TextEncoder().encode(password.value).length >= minimumPasswordLength
);
const passwordsMatch = computed(() => password.value === passwordConfirm.value);
const canSubmit = computed(() => {
  if (username.value === "" || password.value === "") return false;
  if (!createMode.value) return true;
  return passwordLongEnough.value && passwordsMatch.value;
});

const $showError = inject<IToastError>("$showError")!;

const reason = route.query["logout-reason"] ?? null;

const submit = async (event: Event) => {
  event.preventDefault();
  event.stopPropagation();

  if (loading.value || !canSubmit.value) return;
  error.value = "";

  const redirect = (route.query.redirect || "/files/") as string;

  let captcha = "";
  if (recaptcha) {
    captcha = window.grecaptcha.getResponse();

    if (captcha === "") {
      error.value = t("login.wrongCredentials");
      return;
    }
  }

  if (createMode.value) {
    if (password.value !== passwordConfirm.value) {
      error.value = t("login.passwordsDontMatch");
      return;
    }
  }

  loading.value = true;
  try {
    if (createMode.value) {
      await auth.signup(username.value, password.value);
    }

    await auth.login(username.value, password.value, captcha);
    router.push({ path: redirect });
  } catch (e: any) {
    // console.error(e);
    if (e instanceof StatusError) {
      if (e.status === 409) {
        error.value = t("login.usernameTaken");
      } else if (e.status === 403) {
        error.value = t("login.wrongCredentials");
      } else if (e.status === 400) {
        const match = e.message.match(/minimum length is (\d+)/);
        if (match) {
          error.value = t("login.passwordTooShort", { min: match[1] });
        } else {
          error.value = e.message;
        }
      } else {
        $showError(e);
      }
    } else {
      $showError(e);
    }
  } finally {
    loading.value = false;
  }
};

// Run hooks
onMounted(() => {
  if (!recaptcha) return;

  window.grecaptcha.ready(function () {
    window.grecaptcha.render("recaptcha", {
      sitekey: recaptchaKey,
    });
  });
});
</script>
