const app = getApp()

function request(path, method, data) {
  return new Promise((resolve, reject) => {
    wx.request({
      url: `${app.globalData.apiBase}${path}`,
      method,
      data,
      header: {
        "Content-Type": "application/json"
      },
      success(res) {
        if (res.statusCode >= 200 && res.statusCode < 300) {
          resolve(res.data)
          return
        }
        reject(new Error((res.data && res.data.error) || "请求失败"))
      },
      fail(err) {
        reject(new Error(err.errMsg || "网络不可用"))
      }
    })
  })
}

module.exports = {
  createUser(nickname) {
    return request("/users", "POST", { nickname })
  },
  getLeaderboard() {
    return request("/leaderboard?limit=20", "GET")
  },
  createEvent(payload) {
    return request("/events", "POST", payload)
  },
  simulate(payload) {
    return request("/simulate", "POST", payload)
  }
}

