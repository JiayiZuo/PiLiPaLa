const api = require("../../utils/api")

Page({
  data: {
    nickname: "",
    user: {},
    deviceId: "zap_mock_001",
    leaderboard: [],
    myTotal: 0,
    nextCount: 1,
    loading: false,
    creating: false,
    zapping: false
  },

  onLoad() {
    const user = wx.getStorageSync("pilipala_user")
    if (user && user.id) {
      this.setData({ user })
    }
    this.loadLeaderboard()
  },

  onNicknameInput(event) {
    this.setData({ nickname: event.detail.value })
  },

  async createUser() {
    const nickname = this.data.nickname.trim()
    if (!nickname) {
      wx.showToast({ title: "先取个昵称", icon: "none" })
      return
    }

    this.setData({ creating: true })
    try {
      const res = await api.createUser(nickname)
      wx.setStorageSync("pilipala_user", res.user)
      this.setData({ user: res.user, nickname: "" })
      await this.loadLeaderboard()
    } catch (err) {
      wx.showToast({ title: err.message, icon: "none" })
    } finally {
      this.setData({ creating: false })
    }
  },

  async zap() {
    if (!this.data.user.id) return
    await this.submitEvent(this.data.nextCount)
    this.setData({ nextCount: this.data.nextCount >= 3 ? 1 : this.data.nextCount + 1 })
  },

  async simulateBurst() {
    if (!this.data.user.id) return
    this.setData({ zapping: true })
    try {
      const res = await api.simulate({
        userId: this.data.user.id,
        deviceId: this.data.deviceId,
        min: 2,
        max: 7
      })
      this.applyLeaderboard(res.leaderboard || [])
      wx.showToast({ title: `+${res.event.count}`, icon: "success" })
    } catch (err) {
      wx.showToast({ title: err.message, icon: "none" })
    } finally {
      this.setData({ zapping: false })
    }
  },

  async submitEvent(count) {
    this.setData({ zapping: true })
    try {
      const res = await api.createEvent({
        userId: this.data.user.id,
        deviceId: this.data.deviceId,
        count,
        source: "mock"
      })
      this.applyLeaderboard(res.leaderboard || [])
      wx.showToast({ title: `+${count}`, icon: "success" })
    } catch (err) {
      wx.showToast({ title: err.message, icon: "none" })
    } finally {
      this.setData({ zapping: false })
    }
  },

  async loadLeaderboard() {
    this.setData({ loading: true })
    try {
      const res = await api.getLeaderboard()
      this.applyLeaderboard(res.leaderboard || [])
    } catch (err) {
      wx.showToast({ title: err.message, icon: "none" })
    } finally {
      this.setData({ loading: false })
    }
  },

  applyLeaderboard(entries) {
    const leaderboard = entries.map((item) => ({
      ...item,
      lastSeenText: formatTime(item.lastSeen)
    }))
    const me = leaderboard.find((item) => item.userId === this.data.user.id)
    this.setData({
      leaderboard,
      myTotal: me ? me.totalKills : 0
    })
  }
})

function formatTime(value) {
  if (!value) return "刚刚"
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return "刚刚"
  const minutes = Math.max(0, Math.floor((Date.now() - date.getTime()) / 60000))
  if (minutes < 1) return "刚刚"
  if (minutes < 60) return `${minutes}分钟前`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours}小时前`
  return `${Math.floor(hours / 24)}天前`
}

