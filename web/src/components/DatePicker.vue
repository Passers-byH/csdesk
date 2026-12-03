<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    modelValue?: string
    placeholder?: string
  }>(),
  {
    modelValue: '',
    placeholder: '选择日期',
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const open = ref(false)
const dropUp = ref(false)
const root = ref<HTMLElement | null>(null)
const panel = ref<HTMLElement | null>(null)

const WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六']

function parseYMD(v: string) {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec((v || '').trim())
  if (!m) return null
  const y = Number(m[1])
  const mo = Number(m[2])
  const d = Number(m[3])
  const dt = new Date(y, mo - 1, d)
  if (dt.getFullYear() !== y || dt.getMonth() !== mo - 1 || dt.getDate() !== d) return null
  return dt
}

function fmt(d: Date) {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

const view = ref(new Date())
watch(
  () => props.modelValue,
  (v) => {
    const d = parseYMD(v || '')
    if (d) view.value = new Date(d.getFullYear(), d.getMonth(), 1)
  },
  { immediate: true },
)

const title = computed(() => `${view.value.getFullYear()}年${view.value.getMonth() + 1}月`)

const cells = computed(() => {
  const y = view.value.getFullYear()
  const m = view.value.getMonth()
  const first = new Date(y, m, 1)
  const startPad = first.getDay()
  const daysInMonth = new Date(y, m + 1, 0).getDate()
  const prevDays = new Date(y, m, 0).getDate()
  const out: { date: Date; inMonth: boolean; key: string }[] = []
  for (let i = startPad - 1; i >= 0; i--) {
    const date = new Date(y, m - 1, prevDays - i)
    out.push({ date, inMonth: false, key: `p-${fmt(date)}` })
  }
  for (let d = 1; d <= daysInMonth; d++) {
    const date = new Date(y, m, d)
    out.push({ date, inMonth: true, key: `c-${fmt(date)}` })
  }
  while (out.length % 7 !== 0 || out.length < 42) {
    const last = out[out.length - 1].date
    const date = new Date(last.getFullYear(), last.getMonth(), last.getDate() + 1)
    out.push({ date, inMonth: false, key: `n-${fmt(date)}` })
  }
  return out
})

const display = computed(() => props.modelValue || '')

function isSelected(d: Date) {
  return props.modelValue === fmt(d)
}

function isToday(d: Date) {
  return fmt(d) === fmt(new Date())
}

function prevMonth() {
  view.value = new Date(view.value.getFullYear(), view.value.getMonth() - 1, 1)
}

function nextMonth() {
  view.value = new Date(view.value.getFullYear(), view.value.getMonth() + 1, 1)
}

function prevYear() {
  view.value = new Date(view.value.getFullYear() - 1, view.value.getMonth(), 1)
}

function nextYear() {
  view.value = new Date(view.value.getFullYear() + 1, view.value.getMonth(), 1)
}

function pick(d: Date) {
  emit('update:modelValue', fmt(d))
  open.value = false
}

function clear() {
  emit('update:modelValue', '')
  open.value = false
}

function pickToday() {
  emit('update:modelValue', fmt(new Date()))
  open.value = false
}

async function toggle() {
  if (open.value) {
    open.value = false
    return
  }
  open.value = true
  dropUp.value = false
  await nextTick()
  placePanel()
}

function placePanel() {
  if (!root.value || !panel.value) return
  const rect = root.value.getBoundingClientRect()
  const panelH = panel.value.offsetHeight || 320
  const gap = 8
  const spaceBelow = window.innerHeight - rect.bottom - gap
  const spaceAbove = rect.top - gap
  dropUp.value = spaceBelow < panelH && spaceAbove > spaceBelow
}

function onDocClick(e: MouseEvent) {
  if (!open.value || !root.value) return
  if (!root.value.contains(e.target as Node)) open.value = false
}

function onWinChange() {
  if (open.value) placePanel()
}

onMounted(() => {
  document.addEventListener('mousedown', onDocClick)
  window.addEventListener('resize', onWinChange)
  window.addEventListener('scroll', onWinChange, true)
})
onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocClick)
  window.removeEventListener('resize', onWinChange)
  window.removeEventListener('scroll', onWinChange, true)
})
</script>

<template>
  <div ref="root" class="dp">
    <button class="dp-trigger field" type="button" @click="toggle">
      <span :class="{ muted: !display }">{{ display || placeholder }}</span>
      <span class="caret" aria-hidden="true">▾</span>
    </button>
    <div
      v-if="open"
      ref="panel"
      class="dp-panel"
      :class="{ up: dropUp }"
      role="dialog"
      aria-label="选择日期"
    >
      <header class="dp-head">
        <button type="button" class="nav" title="上一年" @click="prevYear">«</button>
        <button type="button" class="nav" title="上一月" @click="prevMonth">‹</button>
        <strong>{{ title }}</strong>
        <button type="button" class="nav" title="下一月" @click="nextMonth">›</button>
        <button type="button" class="nav" title="下一年" @click="nextYear">»</button>
      </header>
      <div class="dp-week">
        <span v-for="w in WEEKDAYS" :key="w">{{ w }}</span>
      </div>
      <div class="dp-grid">
        <button
          v-for="c in cells"
          :key="c.key"
          type="button"
          class="day"
          :class="{
            out: !c.inMonth,
            selected: isSelected(c.date),
            today: isToday(c.date),
          }"
          @click="pick(c.date)"
        >
          {{ c.date.getDate() }}
        </button>
      </div>
      <footer class="dp-foot">
        <button type="button" class="link" @click="clear">清除</button>
        <button type="button" class="link" @click="pickToday">今天</button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.dp {
  position: relative;
  width: 100%;
  z-index: 1;
}

.dp:focus-within {
  z-index: 40;
}

.dp-trigger {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  text-align: left;
  cursor: pointer;
  font: inherit;
}

.dp-trigger .muted {
  color: var(--muted);
}

.caret {
  color: var(--muted);
  font-size: 0.75rem;
}

/* 输入框：跟全局 .field 一致，不用纯白 */
.field {
  min-width: 0;
  padding: 0.45rem 0.65rem;
  border: 1px solid var(--line);
  background: rgba(255, 250, 243, 0.9);
  color: var(--ink);
  border-radius: 14px;
}

.field:focus,
.dp-trigger:focus-visible {
  border-color: var(--ink-soft);
  box-shadow: 0 0 0 3px rgba(26, 90, 107, 0.15);
  outline: none;
}

/* 弹层：不透明主题纸色底 */
.dp-panel {
  position: absolute;
  z-index: 50;
  top: calc(100% + 0.35rem);
  bottom: auto;
  left: 0;
  width: min(18.5rem, 92vw);
  padding: 0.65rem;
  border: 1px solid var(--line);
  background: var(--paper);
  color: var(--text);
  box-shadow: var(--shadow);
}

.dp-panel.up {
  top: auto;
  bottom: calc(100% + 0.35rem);
}

.dp-head {
  display: grid;
  grid-template-columns: auto auto 1fr auto auto;
  align-items: center;
  gap: 0.2rem;
  margin-bottom: 0.45rem;
}

.dp-head strong {
  text-align: center;
  color: var(--ink);
  font-size: 0.92rem;
}

.nav {
  border: 0;
  background: transparent;
  color: var(--muted);
  cursor: pointer;
  width: 1.7rem;
  height: 1.7rem;
  border-radius: 0.25rem;
}

.nav:hover {
  background: var(--mist);
  color: var(--ink);
}

.dp-week,
.dp-grid {
  display: grid;
  grid-template-columns: repeat(7, 1fr);
  gap: 0.15rem;
}

.dp-week span {
  text-align: center;
  font-size: 0.75rem;
  color: var(--muted);
  padding: 0.2rem 0;
}

.day {
  border: 0;
  background: transparent;
  color: var(--ink);
  height: 2rem;
  border-radius: 0.25rem;
  cursor: pointer;
  font: inherit;
  font-size: 0.85rem;
}

.day:hover {
  background: var(--mist);
}

.day.out {
  color: color-mix(in srgb, var(--muted) 65%, transparent);
}

.day.today {
  box-shadow: inset 0 0 0 1px var(--ink-soft);
}

.day.selected {
  background: color-mix(in srgb, var(--amber) 28%, var(--paper));
  color: var(--ink-deep);
  font-weight: 600;
}

.dp-foot {
  display: flex;
  justify-content: space-between;
  margin-top: 0.45rem;
  padding-top: 0.35rem;
  border-top: 1px solid var(--line);
}

.link {
  border: 0;
  background: transparent;
  color: var(--ink);
  cursor: pointer;
  font: inherit;
  font-size: 0.85rem;
  padding: 0.2rem 0.35rem;
}

.link:hover {
  color: var(--ink-soft);
  text-decoration: underline;
}
</style>
