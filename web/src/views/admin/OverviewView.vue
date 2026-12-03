<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { api } from '../../lib/api'

const stats = ref<Record<string, number | boolean>>({})
const engine = ref('gnet')
const error = ref('')
let timer = 0

async function load() {
  try {
    const [s, h] = await Promise.all([api.stats(), api.health()])
    stats.value = s
    engine.value = h.engine
    error.value = ''
  } catch (e) {
    error.value = e instanceof Error ? e.message : '无法连接 API'
  }
}

onMounted(() => {
  load()
  timer = window.setInterval(load, 4000)
})
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <div class="overview">
    <header>
      <h2>运营总览</h2>
      <p>即时通道引擎：{{ engine }} · 数据来自 PostgreSQL · 每 4 秒刷新</p>
    </header>

    <p v-if="error" class="error">{{ error }}</p>

    <div class="cards">
      <article>
        <span>会话总数</span>
        <strong>{{ stats.sessions ?? '—' }}</strong>
      </article>
      <article>
        <span>助手接待</span>
        <strong>{{ stats.stageAgent ?? '—' }}</strong>
      </article>
      <article>
        <span>排队中</span>
        <strong>{{ stats.stageQueued ?? '—' }}</strong>
      </article>
      <article>
        <span>人工中</span>
        <strong>{{ stats.stageHuman ?? '—' }}</strong>
      </article>
      <article>
        <span>在线坐席</span>
        <strong>{{ stats.csOnline ?? '—' }}</strong>
      </article>
      <article>
        <span>知识条目</span>
        <strong>{{ stats.knowledgeDocs ?? '—' }}</strong>
      </article>
      <article>
        <span>大模型</span>
        <strong>{{ stats.llmReady ? '已就绪' : '未启用' }}</strong>
      </article>
      <article>
        <span>已向量化</span>
        <strong>{{ stats.kbEmbedded ?? '—' }}</strong>
      </article>
    </div>

    <p v-if="!stats.llmReady" class="warn">
      客户接入时要走 AI 回答，请先到「大模型」页填写 API Base / Key 并启用，再执行知识库向量化。
    </p>

    <section class="flow">
      <h3>标准接待流</h3>
      <ol>
        <li>用户从 H5 接入，先与 AI 助手对话。</li>
        <li>助手检索知识库，并由大模型生成回答（未配置密钥时回落原文检索）。</li>
        <li>用户转人工或助手判断需升级时进入队列。</li>
        <li>系统按技能（账单 / 产品 / 技术 / 综合）分配坐席。</li>
        <li>客服在接待台接手并结束会话。</li>
      </ol>
    </section>
  </div>
</template>

<style scoped>
.overview {
  padding-bottom: 1.5rem;
}

header h2 {
  margin: 0;
  font-family: var(--font-serif);
  color: var(--ink);
}

header p {
  margin: 0.35rem 0 0;
  color: var(--muted);
}

.error {
  color: var(--danger);
}

.warn {
  margin: 1rem 0 0;
  padding: 0.85rem 1rem;
  border-radius: 12px;
  background: rgba(196, 120, 40, 0.12);
  color: var(--amber-deep);
  font-size: 0.92rem;
}

.cards {
  margin-top: 1.2rem;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.75rem;
}

.cards article {
  padding: 1rem 1.1rem;
  border-radius: var(--radius);
  background: rgba(255, 250, 243, 0.75);
  border: 1px solid var(--line);
  animation: rise-in 0.4s ease both;
}

.cards span {
  color: var(--muted);
  font-size: 0.85rem;
}

.cards strong {
  display: block;
  margin-top: 0.45rem;
  font-size: 1.8rem;
  color: var(--ink);
  font-family: var(--font-serif);
}

.flow {
  margin-top: 1.2rem;
  padding: 1rem 1.1rem;
  border-radius: var(--radius);
  background: rgba(11, 61, 74, 0.06);
  border: 1px solid var(--line);
}

.flow h3 {
  margin: 0 0 0.6rem;
  color: var(--ink);
}

.flow ol {
  margin: 0;
  padding-left: 1.1rem;
  color: var(--text);
  line-height: 1.7;
}

@media (max-width: 800px) {
  .cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
