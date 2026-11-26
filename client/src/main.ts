import { createApp } from 'vue'
import { createPinia } from 'pinia'

import App from './App.vue'
import router from './router'
import { bindRouter, useGameStore } from './stores/game'
import './assets/main.css'

bindRouter(router)

const app = createApp(App)
app.use(createPinia())
app.use(router)

await router.isReady()
app.mount('#app')
useGameStore().boot()
