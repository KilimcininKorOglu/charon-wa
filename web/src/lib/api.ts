import axios from "axios"

const api = axios.create({
  baseURL: "/",
  headers: { "Content-Type": "application/json" },
  withCredentials: true,
})

// Response interceptor: redirect to login on 401. On the login page a redirect
// would reload the page and remove the error message of a failed login. A wrong
// old password on the profile page also answers 401, but the session is valid.
api.interceptors.response.use(
  (response) => response,
  async (error) => {
    const sessionEnded = error.response?.status === 401 && error.response.data?.error?.code !== "INVALID_OLD_PASSWORD"
    if (sessionEnded && window.location.pathname !== "/login") {
      window.location.href = "/login"
    }
    return Promise.reject(error)
  }
)

export default api
