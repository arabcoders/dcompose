<script setup lang="ts">
import UEmpty from '@nuxt/ui/components/Empty.vue'

withDefaults(defineProps<{ title: string; embedded?: boolean }>(), {
  embedded: false,
})
</script>

<template>
  <UEmpty
    variant="naked"
    :class="{ 'app-card': !embedded }"
    :title="title"
    :ui="{ title: 'sr-only', header: 'w-full' }"
  >
    <template #leading>
      <svg
        aria-hidden="true"
        class="max-w-full"
        :class="14 < title.length ? 'w-60' : 'w-52'"
        viewBox="-40 16 400 270"
        stroke="#201D32"
        stroke-width="4"
        stroke-linecap="round"
        stroke-linejoin="round"
      >
        <path
          fill="#837995"
          d="M100 195 153 197 155 242 141 276 83 276 79 261Z M173 197 223 193 242 261 235 276 181 276 165 239Z"
        />
        <path
          fill="#D8CEDC"
          d="M99 211 140 218 132 253 89 249Z M181 219 219 211 231 249 190 255Z"
        />
        <path
          fill="var(--kado-primary)"
          d="M79 256 132 258 141 276 71 276 68 268Z M189 258 240 256 252 268 249 276 179 276Z"
        />
        <path fill="var(--kado-primary)" d="M38 170 46 138 76 124 110 136 115 167Z" />
        <path fill="var(--kado-highlight)" stroke="none" d="M49 139 76 126 106 136 82 149Z" />
        <path fill="#D8CEDC" d="M215 139 247 125 276 142 281 170 212 166Z" />
        <path
          fill="var(--kado-secondary)"
          d="M88 65 104 29 117 25 129 34 114 69Z M205 65 198 32 211 25 225 34 237 72Z"
        />
        <path
          fill="#D8CEDC"
          d="M79 80 99 54 139 43 191 43 224 58 243 85 240 129 219 151 111 151 82 129Z"
        />
        <path fill="#F7EDF1" d="M99 54 139 43 191 43 224 58 207 66 151 56 112 70Z" />
        <path
          fill="#201D32"
          d="M100 83 119 66 160 60 200 65 222 81 225 119 210 137 116 137 100 121Z"
        />
        <path
          fill="#837995"
          d="M82 84 96 77 106 86 106 114 94 125 80 116Z M225 82 242 86 248 113 235 126 225 119Z"
        />
        <rect
          x="85"
          y="88"
          width="10"
          height="24"
          rx="3"
          fill="var(--kado-success)"
          stroke="none"
        />
        <path stroke="var(--kado-secondary)" stroke-width="13" d="M136 96v14 M187 96v14" />
        <path
          fill="var(--kado-primary)"
          d="M92 128 Q150 142 227 127 L238 140 222 154 114 157 85 142Z"
        />
        <path
          fill="var(--kado-highlight)"
          stroke="none"
          d="M96 132 Q160 154 230 136 L221 147 Q158 164 107 145Z"
        />
        <rect x="-16" y="152" width="352" height="84" rx="14" fill="var(--kado-primary)" />
        <rect x="-6" y="161" width="332" height="64" rx="7" fill="#F7F4FA" stroke-width="3" />
        <text
          x="160"
          y="194"
          dominant-baseline="central"
          text-anchor="middle"
          font-family="system-ui, sans-serif"
          :font-size="14 < title.length ? 28 : 34"
          font-weight="700"
          fill="#201D32"
          stroke="none"
        >
          {{ title }}
        </text>
        <path
          fill="#837995"
          d="M-33 182 -23 170 0 170 11 182V208L0 218H-21L-33 206Z M353 182 343 170 320 170 309 182V208L320 218H341L353 206Z"
        />
        <path
          fill="#D8CEDC"
          d="M-20 170H5Q17 170 17 181V202Q17 212 5 212H-20Z M340 170H315Q303 170 303 181V202Q303 212 315 212H340Z"
        />
        <path fill="none" stroke-width="3" d="M-10 184H16 M-10 198H16 M330 184H304 M330 198H304" />
      </svg>
    </template>
  </UEmpty>
</template>
