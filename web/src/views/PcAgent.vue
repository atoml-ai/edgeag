<template>
  <div class="pc-agent-page">
    <div class="page-header">
      <div>
        <h1 class="page-title">
          <el-icon><Monitor /></el-icon>
          AI 助手
        </h1>
        <p class="page-description">AI 编码助手，通过 OpenAI 协议调用后端模型</p>
      </div>
    </div>

    <div class="main-content">
      <!-- 左侧：对话区域 -->
      <div class="chat-section">
        <template v-if="currentSession">
          <el-card>
            <template #header>
              <div class="card-header">
                <span>对话 - {{ currentSession.id }}</span>
                <div>
                  <el-tag v-if="currentSession.model" type="success">{{ currentSession.model }}</el-tag>
                </div>
              </div>
            </template>

            <!-- 消息列表 -->
            <div class="message-list" ref="messageListRef">
              <div
                v-for="(msg, index) in messages"
                :key="index"
                class="message-item"
                :class="msg.role"
              >
                <div class="message-role">
                  <el-icon v-if="msg.role === 'user'"><User /></el-icon>
                  <el-icon v-else><Monitor /></el-icon>
                  {{ msg.role === 'user' ? '你' : 'AI 助手' }}
                </div>
                <div v-if="msg.content" class="message-content">{{ msg.content }}</div>
                <!-- 工具调用卡片 -->
                <div
                  v-if="msg.toolCalls && msg.toolCalls.length"
                  class="tool-calls"
                >
                  <div
                    v-for="(tc, ti) in msg.toolCalls"
                    :key="ti"
                    class="tool-card"
                    :class="{ denied: tc.denied }"
                  >
                    <div class="tool-card-header">
                      <el-icon><Cpu /></el-icon>
                      <span class="tool-name">{{ tc.name }}</span>
                      <el-tag v-if="tc.denied" type="danger" size="small">已拒绝</el-tag>
                      <el-tag v-else-if="tc.result !== undefined" type="success" size="small">完成</el-tag>
                      <el-tag v-else type="warning" size="small">执行中</el-tag>
                    </div>
                    <div class="tool-input">
                      <pre>{{ tc.input }}</pre>
                    </div>
                    <div v-if="tc.result !== undefined" class="tool-result">
                      <pre>{{ tc.result }}</pre>
                    </div>
                    <div v-if="tc.error" class="tool-error">{{ tc.error }}</div>
                  </div>
                </div>
              </div>
              <div v-if="messages.length === 0" class="empty-messages">
                <el-empty description="发送消息开始对话" />
              </div>
            </div>

            <!-- 状态提示 -->
            <div v-if="statusText" class="status-bar">
              <el-icon class="is-loading"><Loading /></el-icon>
              <span>{{ statusText }}</span>
            </div>

            <!-- 输入框 -->
            <div class="input-area">
              <el-input
                v-model="inputMessage"
                type="textarea"
                :rows="3"
                placeholder="输入你的编程任务描述... (Ctrl+Enter 发送)"
                @keydown.enter.ctrl="sendMessage"
                :disabled="sending"
              />
              <el-button
                type="primary"
                :loading="sending"
                :disabled="!inputMessage.trim() || sending"
                @click="sendMessage"
              >
                <el-icon v-if="!sending"><Promotion /></el-icon>
                {{ sending ? '处理中...' : '发送' }}
              </el-button>
            </div>
          </el-card>
        </template>
        <template v-else>
          <el-card>
            <el-empty description="请先选择或创建一个会话">
              <el-button type="primary" @click="createSession">新建会话</el-button>
            </el-empty>
          </el-card>
        </template>
      </div>

      <!-- 右侧：会话管理 -->
      <div class="session-section">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>会话列表</span>
              <el-button type="primary" size="small" @click="createSession" :loading="creating">
                <el-icon><Plus /></el-icon>
                新建
              </el-button>
            </div>
          </template>

          <div class="session-list" v-loading="loadingSessions">
            <div
              v-for="session in sessions"
              :key="session.id"
              class="session-item"
              :class="{ active: currentSession?.id === session.id }"
              @click="selectSession(session)"
            >
              <div class="session-item-header">
                <span class="session-title" :title="session.title || session.id.slice(-8)">
                  {{ session.title || session.id.slice(-8) }}
                </span>
                <el-button
                  type="danger"
                  link
                  size="small"
                  @click.stop="deleteSession(session.id)"
                >
                  <el-icon><Delete /></el-icon>
                </el-button>
              </div>
              <div class="session-item-meta">
                <span v-if="session.model" class="session-model">{{ session.model }}</span>
                <span class="session-time">{{ formatTime(session.created_at) }}</span>
              </div>
            </div>
            <div v-if="sessions.length === 0" class="no-sessions">
              <el-empty description="暂无会话" :image-size="60" />
            </div>
          </div>
        </el-card>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, nextTick } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Monitor, Plus, User, Promotion, Loading, Cpu, Delete } from '@element-plus/icons-vue'
interface Session {
  id: string
  model: string
  created_at: string
  workspace?: string
  title?: string
}

interface ToolCall {
  name: string
  input: string
  result?: string
  error?: string
  denied?: boolean
}

interface Message {
  role: 'user' | 'assistant'
  content: string
  toolCalls?: ToolCall[]
}

const sessions = ref<Session[]>([])
const currentSession = ref<Session | null>(null)
const messages = ref<Message[]>([])
const inputMessage = ref('')
const loadingSessions = ref(false)
const creating = ref(false)
const sending = ref(false)
const statusText = ref('')
const messageListRef = ref<HTMLElement>()
const sessionTitles = ref<Map<string, string>>(new Map())

// AI Assistant 独立服务地址
// - 开发模式：走 vite proxy（空字符串）
// - 生产模式：同源（空字符串）
const AI_ASSISTANT_BASE = import.meta.env.VITE_AI_ASSISTANT_BASE || ''

const getAuthHeaders = () => ({
  'Content-Type': 'application/json',
})

const loadSessions = async () => {
  loadingSessions.value = true
  try {
    const res = await fetch(`${AI_ASSISTANT_BASE}/api/v1/pc-agent/sessions`)
    if (res.ok) {
      const data = await res.json()
      sessions.value = data?.sessions || []
    }
  } catch (error) {
    console.error('Failed to load sessions:', error)
  } finally {
    loadingSessions.value = false
  }
}

const createSession = async () => {
  creating.value = true
  try {
    const res = await fetch(`${AI_ASSISTANT_BASE}/api/v1/pc-agent/sessions`, {
      method: 'POST',
      headers: getAuthHeaders(),
      body: JSON.stringify({ workspace: '.' })
    })
    const data = await res.json()
    if (!res.ok) {
      ElMessage.error(data?.error || '创建会话失败')
      return
    }
    if (data?.id) {
      ElMessage.success('会话创建成功')
      await loadSessions()
      selectSession(data)
    }
  } catch (error) {
    ElMessage.error('创建会话失败')
  } finally {
    creating.value = false
  }
}

const selectSession = (session: Session) => {
  currentSession.value = session
  messages.value = []
  connectEventSource(session.id)
}

let currentEventSource: EventSource | null = null
let currentAssistantMsg: Message | null = null
let currentToolCall: ToolCall | null = null
let lastEventId: string | null = null  // 用于去重

const connectEventSource = async (sessionId: string) => {
  if (currentEventSource) {
    currentEventSource.close()
    currentEventSource = null
  }

  statusText.value = '正在连接事件流...'
  const eventSource = new EventSource(
    `${AI_ASSISTANT_BASE}/api/v1/pc-agent/events/${sessionId}`
  )

  eventSource.onopen = () => {
    statusText.value = ''
    console.log('[PC Agent] SSE connected')
  }

  eventSource.onmessage = async (event) => {
    try {
      const data = JSON.parse(event.data)
      
      // 事件去重：如果有 lastEventId 且与当前相同，跳过
      // 注意：标准 EventSource 使用 event.lastEventId，但这里我们用内容去重
      const eventKey = `${data.type}_${data.content || ''}_${data.tool_name || ''}_${data.confirm_id || ''}`
      if (eventKey === lastEventId) {
        console.log('[PC Agent] Duplicate event skipped:', data.type)
        return
      }
      lastEventId = eventKey
      
      console.log('[PC Agent] SSE event:', data.type)

      switch (data.type) {
        case 'connected':
          // 连接成功
          break

        case 'agent_start':
          statusText.value = 'AI 正在处理...'
          // 重置状态，准备新的对话轮次
          currentAssistantMsg = null
          currentToolCall = null
          break

        case 'message_start':
          // 新的助手消息开始
          currentAssistantMsg = { role: 'assistant', content: '', toolCalls: [] }
          messages.value.push(currentAssistantMsg)
          statusText.value = 'AI 正在思考...'
          break

        case 'message_update':
          // 文本增量
          if (!currentAssistantMsg) {
            currentAssistantMsg = { role: 'assistant', content: '', toolCalls: [] }
            messages.value.push(currentAssistantMsg)
          }
          currentAssistantMsg.content += data.content || ''
          scrollToBottom()
          break

        case 'message_end':
          // 助手消息结束（本轮）
          statusText.value = ''
          break

        case 'tool_start':
          // 工具调用开始
          if (!currentAssistantMsg) {
            currentAssistantMsg = { role: 'assistant', content: '', toolCalls: [] }
            messages.value.push(currentAssistantMsg)
          }
          currentToolCall = {
            name: data.tool_name || '',
            input: data.tool_input || ''
          }
          currentAssistantMsg.toolCalls = currentAssistantMsg.toolCalls || []
          currentAssistantMsg.toolCalls.push(currentToolCall)
          statusText.value = `正在执行工具: ${data.tool_name || ''}`
          scrollToBottom()
          break

        case 'tool_end':
          // 工具调用结束
          if (currentToolCall) {
            currentToolCall.result = data.tool_result || ''
            currentToolCall = null
          }
          statusText.value = ''
          scrollToBottom()
          break

        case 'tool_permission_request':
          // 权限确认请求（个人版交互式确认）：弹窗让用户选择是否允许工具执行
          try {
            const toolName = data.tool_name || '未知工具'
            const toolInput = data.tool_input || ''
            const confirmId = data.confirm_id || ''
            
            // 根据工具名称判断风险等级
            const riskLevel = toolName === 'bash' ? 'high' : (toolName.includes('write') || toolName.includes('edit') ? 'medium' : 'low')
            const riskColor = riskLevel === 'high' ? '#f56c6c' : (riskLevel === 'medium' ? '#e6a23c' : '#67c23a')
            const riskText = riskLevel === 'high' ? '高风险' : (riskLevel === 'medium' ? '中风险' : '低风险')
            
            // 尝试解析 JSON 参数并格式化显示
            let formattedInput = toolInput
            try {
              const parsed = JSON.parse(toolInput)
              formattedInput = JSON.stringify(parsed, null, 2)
            } catch {
              // 不是 JSON，保持原样
            }

            // 工具描述映射
            const toolDescriptions: Record<string, string> = {
              'bash': '执行 Shell 命令，可能修改系统状态',
              'write_file': '创建或覆盖文件内容',
              'edit_file': '修改已有文件的部分内容',
              'read_file': '读取文件内容（只读）',
              'list_dir': '列出目录内容（只读）',
            }
            const toolDesc = toolDescriptions[toolName] || '执行操作'

            // 显示自定义确认对话框，支持三个选项：允许(Y)、拒绝(N)、本次会话允许所有(A)
            const result = await new Promise<{ action: 'allow' | 'deny' | 'trust'; trustTool: boolean }>((resolve) => {
              const tempDiv = document.createElement('div')
              tempDiv.innerHTML = `
                <div class="perm-dialog-body">
                  <div class="perm-header">
                    <div class="perm-tool-name">
                      <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" style="color: ${riskColor}; flex-shrink: 0;">
                        <path d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z"/>
                      </svg>
                      <span>${toolName}</span>
                    </div>
                    <span class="perm-risk-badge" style="background: ${riskColor}20; color: ${riskColor}; border: 1px solid ${riskColor}40;">${riskText}</span>
                  </div>
                  <div class="perm-desc">${toolDesc}</div>
                  <div class="perm-section">
                    <div class="perm-section-title">调用参数</div>
                    <pre class="perm-code">${formattedInput}</pre>
                  </div>
                  <div class="perm-hint">选择"允许所有"将跳过本次会话内同类工具的所有确认</div>
                </div>
              `

              // MutationObserver：监听按钮组出现时注入"允许所有"按钮
              // 每次新对话框都会触发，确保按钮始终存在
              const closeDialog = () => {
                const msgbox = document.querySelector('.pc-agent-permission-dialog')
                if (msgbox) {
                  const msgContainer = msgbox.closest('.el-message-box__wrapper') || msgbox.parentElement
                  if (msgContainer) msgContainer.remove()
                }
                const overlays = document.querySelectorAll('.el-overlay')
                overlays.forEach(el => el.remove())
              }

              const observer = new MutationObserver(() => {
                const btnGroup = document.querySelector('.pc-agent-permission-dialog .el-message-box__btns')
                if (btnGroup && !btnGroup.querySelector('[data-trust-btn]')) {
                  const trustBtn = document.createElement('button')
                  trustBtn.className = 'el-button el-button--success'
                  trustBtn.setAttribute('data-trust-btn', '1')
                  trustBtn.innerHTML = '允许所有 (A)'
                  trustBtn.title = '本次会话内所有工具自动通过，无需再次询问'
                  trustBtn.onclick = () => {
                    observer.disconnect()
                    resolve({ action: 'trust', trustTool: true })
                    closeDialog()
                  }
                  btnGroup.insertBefore(trustBtn, btnGroup.firstChild)
                }
              })
              observer.observe(document.body, { childList: true, subtree: true })

              ElMessageBox({
                title: '工具权限确认',
                message: tempDiv.innerHTML,
                type: 'warning',
                dangerouslyUseHTMLString: true,
                showCancelButton: true,
                showConfirmButton: true,
                confirmButtonText: '允许 (Y)',
                cancelButtonText: '拒绝 (N)',
                showClose: true,
                closeOnClickModal: false,
                closeOnPressEscape: false,
                closeOnHashChange: false,
                distinguishCancelAndClose: true,
                customClass: 'pc-agent-permission-dialog',
                beforeClose: (action, instance, done) => {
                  if (action === 'close') {
                    done()
                    observer.disconnect()
                    resolve({ action: 'deny', trustTool: false })
                  } else {
                    done()
                  }
                }
              }).then(() => {
                observer.disconnect()
                resolve({ action: 'allow', trustTool: false })
              }).catch((action) => {
                observer.disconnect()
                if (action === 'cancel') {
                  resolve({ action: 'deny', trustTool: false })
                }
              })
            })

            const approved = result.action !== 'deny'
            const trustTool = result.trustTool
            // 调用 confirm API 回传结果
            await fetch(`${AI_ASSISTANT_BASE}/api/v1/pc-agent/sessions/${sessionId}/confirm?confirm_id=${encodeURIComponent(confirmId)}`, {
              method: 'POST',
              headers: {
                'Content-Type': 'application/json',
              },
              body: JSON.stringify({ approved, trust_tool: trustTool })
            })
            if (approved) {
              if (trustTool) {
                ElMessage.success(`已允许本次会话内所有 ${toolName} 工具调用`)
              } else {
                ElMessage.success(`已允许执行工具: ${toolName}`)
              }
            }
          } catch (e) {
            console.error('[PC Agent] Permission confirm error:', e)
          }
          break

        case 'tool_denied':
          // 工具被拒绝
          if (currentToolCall) {
            currentToolCall.denied = true
            currentToolCall.error = data.error || '权限被拒绝'
            currentToolCall = null
          } else if (currentAssistantMsg) {
            currentAssistantMsg.content += `\n[工具 ${data.tool_name || ''} 被拒绝: ${data.error || ''}]`
          }
          statusText.value = ''
          scrollToBottom()
          break

        case 'agent_end':
          sending.value = false
          statusText.value = ''
          // 重置状态，但不清除消息历史
          currentAssistantMsg = null
          currentToolCall = null
          lastEventId = null  // 重置事件去重
          break

        case 'error':
          if (!currentAssistantMsg) {
            currentAssistantMsg = { role: 'assistant', content: '', toolCalls: [] }
            messages.value.push(currentAssistantMsg)
          }
          currentAssistantMsg.content += `\n[错误: ${data.error}]`
          currentAssistantMsg = null
          currentToolCall = null
          sending.value = false
          statusText.value = ''
          lastEventId = null  // 重置事件去重
          ElMessage.error(data.error || '处理失败')
          break
      }
    } catch (e) {
      console.error('Failed to parse SSE event:', e)
    }
  }

  eventSource.onerror = (e) => {
    console.error('[PC Agent] SSE error:', e)
    // EventSource 在连接失败时会自动重试，但如果是 401 则会无限重试
    // 检查 readyState 判断是否需要手动处理
    if (eventSource.readyState === EventSource.CLOSED) {
      statusText.value = '事件流连接已关闭（可能权限不足或会话不存在）'
      sending.value = false
    } else {
      statusText.value = '事件流连接断开，正在重连...'
    }
    eventSource.close()
    currentEventSource = null
  }

  currentEventSource = eventSource
}

const deleteSession = async (id: string) => {
  try {
    await ElMessageBox.confirm('确定删除此会话？', '确认')
    await fetch(`${AI_ASSISTANT_BASE}/api/v1/pc-agent/sessions/${id}`, {
      method: 'DELETE',
    })
    ElMessage.success('会话已删除')
    if (currentSession.value?.id === id) {
      currentSession.value = null
      messages.value = []
      if (currentEventSource) {
        currentEventSource.close()
        currentEventSource = null
      }
    }
    await loadSessions()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除会话失败')
    }
  }
}

const sendMessage = async () => {
  if (!inputMessage.value.trim() || !currentSession.value) return

  const userMessage = inputMessage.value.trim()
  messages.value.push({ role: 'user', content: userMessage })
  inputMessage.value = ''
  sending.value = true
  statusText.value = '正在发送...'

  // 如果是第一条消息，提取作为会话标题
  if (messages.value.filter(m => m.role === 'user').length === 1) {
    const title = userMessage.length > 50 ? userMessage.slice(0, 50) + '...' : userMessage
    sessionTitles.value.set(currentSession.value.id, title)
    // 更新会话列表中的标题
    const session = sessions.value.find(s => s.id === currentSession.value?.id)
    if (session) {
      session.title = title
    }
  }

  await nextTick()
  scrollToBottom()

  try {
    const res = await fetch(`${AI_ASSISTANT_BASE}/api/v1/pc-agent/prompt`, {
      method: 'POST',
      headers: getAuthHeaders(),
      body: JSON.stringify({
        session_id: currentSession.value.id,
        content: userMessage
      })
    })

    if (!res.ok) {
      const data = await res.json()
      ElMessage.error(data?.error || '发送消息失败')
      sending.value = false
      statusText.value = ''
    }
  } catch (error) {
    ElMessage.error('发送消息失败')
    sending.value = false
    statusText.value = ''
  } finally {
    await nextTick()
    scrollToBottom()
  }
}

const scrollToBottom = () => {
  if (messageListRef.value) {
    messageListRef.value.scrollTop = messageListRef.value.scrollHeight
  }
}

const formatTime = (time: string) => {
  if (!time) return ''
  return new Date(time).toLocaleString()
}

onMounted(() => {
  loadSessions()
})
</script>

<style scoped>
.pc-agent-page {
  padding: 20px;
  height: calc(100vh - 60px);
  display: flex;
  flex-direction: column;
}

.page-header {
  margin-bottom: 20px;
  flex-shrink: 0;
}

.page-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 8px 0;
  font-size: 24px;
}

.page-description {
  color: #666;
  margin: 0;
}

.main-content {
  display: flex;
  gap: 20px;
  flex: 1;
  min-height: 0;
}

.session-section {
  width: 320px;
  flex-shrink: 0;
}

.session-section .el-card {
  height: 100%;
}

.session-section .el-card :deep(.el-card__body) {
  height: calc(100% - 60px);
  overflow-y: auto;
  padding: 12px;
}

.session-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.session-item {
  padding: 12px;
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  cursor: pointer;
  transition: all 0.2s;
}

.session-item:hover {
  border-color: #409eff;
  background: #f5f7fa;
}

.session-item.active {
  border-color: #409eff;
  background: #ecf5ff;
}

.session-item-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;
}

.session-title {
  font-weight: 600;
  font-size: 14px;
  color: #303133;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 1;
  min-width: 0;
}

.session-item-meta {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 12px;
  color: #909399;
}

.session-model {
  background: #f0f2f5;
  padding: 2px 6px;
  border-radius: 4px;
}

.no-sessions {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 200px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.chat-section {
  flex: 1;
  min-width: 0;
}

.chat-section .el-card {
  height: 100%;
}

.chat-section .el-card :deep(.el-card__body) {
  height: calc(100% - 60px);
  display: flex;
  flex-direction: column;
  padding: 16px;
}

.message-list {
  flex: 1;
  overflow-y: auto;
  border: 1px solid #eee;
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 12px;
}

.message-item {
  margin-bottom: 16px;
}

.message-item.user {
  text-align: right;
}

.message-item.user .message-content {
  background: #409eff;
  color: white;
  display: inline-block;
  padding: 8px 12px;
  border-radius: 8px;
  max-width: 70%;
}

.message-item.assistant .message-content {
  background: #f4f4f5;
  display: inline-block;
  padding: 8px 12px;
  border-radius: 8px;
  max-width: 70%;
  white-space: pre-wrap;
}

.message-role {
  font-size: 12px;
  color: #999;
  margin-bottom: 4px;
  display: flex;
  align-items: center;
  gap: 4px;
}

.message-item.user .message-role {
  justify-content: flex-end;
}

.empty-messages {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 100%;
}

.status-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  margin-bottom: 12px;
  background: #ecf5ff;
  border-radius: 6px;
  color: #409eff;
  font-size: 14px;
}

.input-area {
  display: flex;
  gap: 12px;
  align-items: flex-end;
}

.input-area .el-textarea {
  flex: 1;
}

.no-session {
  margin-top: 40px;
}

.tool-calls {
  margin-top: 8px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.tool-card {
  border: 1px solid #dcdfe6;
  border-radius: 6px;
  padding: 8px 12px;
  background: #fafafa;
  font-size: 13px;
  text-align: left;
}

.tool-card.denied {
  border-color: #f56c6c;
  background: #fef0f0;
}

.tool-card-header {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
  font-weight: 600;
}

.tool-name {
  color: #409eff;
}

.tool-input pre,
.tool-result pre {
  margin: 4px 0;
  padding: 6px 8px;
  background: #fff;
  border-radius: 4px;
  white-space: pre-wrap;
  word-break: break-all;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 12px;
  max-height: 200px;
  overflow-y: auto;
}

.tool-result pre {
  border-left: 3px solid #67c23a;
}

.tool-error {
  color: #f56c6c;
  margin-top: 4px;
  font-size: 12px;
}
</style>

<style>
.pc-agent-permission-dialog .el-message-box__btns {
  display: flex;
  justify-content: center;
  gap: 8px;
}

.pc-agent-permission-dialog .el-message-box__btns .el-button {
  min-width: 80px;
  height: 32px;
  padding: 8px 16px;
  font-size: 14px;
}

.perm-dialog-body {
  padding: 4px 0;
}

.perm-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.perm-tool-name {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 16px;
  font-weight: 600;
  color: #303133;
}

.perm-risk-badge {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 4px;
  font-weight: 500;
}

.perm-desc {
  color: #606266;
  font-size: 14px;
  margin-bottom: 16px;
  line-height: 1.5;
}

.perm-section {
  margin-bottom: 12px;
}

.perm-section-title {
  font-size: 12px;
  color: #909399;
  margin-bottom: 6px;
  font-weight: 500;
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.perm-code {
  max-height: 200px;
  overflow: auto;
  background: #f5f7fa;
  border: 1px solid #e4e7ed;
  border-radius: 6px;
  padding: 10px 12px;
  font-family: 'Consolas', 'Monaco', 'Courier New', monospace;
  font-size: 12px;
  line-height: 1.6;
  margin: 0;
  white-space: pre-wrap;
  word-break: break-all;
  color: #303133;
}

.perm-hint {
  color: #909399;
  font-size: 12px;
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px solid #ebeef5;
  line-height: 1.5;
}
</style>
