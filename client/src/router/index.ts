import { createRouter, createWebHistory } from 'vue-router'
import HomeView from '@/views/HomeView.vue'
import SetsView from '@/views/SetsView.vue'
import RoomView from '@/views/RoomView.vue'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', name: 'home', component: HomeView },
    { path: '/sets', name: 'sets', component: SetsView },
    { path: '/room/:code', name: 'room', component: RoomView },
  ],
})

router.afterEach((to) => {
  if (to.name === 'sets') {
    document.title = 'Wavelength sets'
    return
  }
  if (to.name === 'room') {
    document.title = `Wavelength ${String(to.params.code ?? '')}`
    return
  }
  document.title = 'Wavelength'
})

export default router
