<script setup lang="ts">
import { ref } from 'vue'
import UButton from '@nuxt/ui/components/Button.vue'
import UCheckbox from '@nuxt/ui/components/Checkbox.vue'
import UFormField from '@nuxt/ui/components/FormField.vue'
import UTextarea from '@nuxt/ui/components/Textarea.vue'
import { runCommandToCompose } from '~/utils/run-command'

const props = defineProps<{ compose: string; replaceByDefault: boolean; disabled: boolean }>()
const emit = defineEmits<{ converted: [compose: string] }>()
const command = ref('')
const replace = ref(props.replaceByDefault)
const error = ref('')

const convert = () => {
  if (props.disabled || !command.value.trim()) {
    return
  }
  try {
    emit('converted', runCommandToCompose(command.value, replace.value ? undefined : props.compose))
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "Couldn't convert the run command."
  }
}
</script>

<template>
  <form class="space-y-3 border-b border-default p-4" @submit.prevent="convert">
    <UFormField label="Run command" name="run-command" :error="error || undefined">
      <UTextarea
        v-model="command"
        placeholder="docker run -p 8080:80 nginx:alpine"
        :rows="4"
        :disabled="disabled"
        spellcheck="false"
        class="w-full font-mono"
        @update:model-value="error = ''"
      />
    </UFormField>
    <UCheckbox
      v-model="replace"
      label="Replace Compose file"
      description="Leave unchecked to add a service to the current file."
      :disabled="disabled"
      @update:model-value="error = ''"
    />
    <UButton type="submit" size="sm" :disabled="disabled || !command.trim()">
      Convert to Compose
    </UButton>
  </form>
</template>
