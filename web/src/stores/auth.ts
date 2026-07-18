import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

export const useAuthStore = defineStore('auth', () => {
  const accessToken = ref('')
  const isAuthenticated = computed(() => true)

  return { accessToken, isAuthenticated }
})
