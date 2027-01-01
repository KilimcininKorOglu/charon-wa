import axios from "axios"

const api = axios.create({
  baseURL: "/",
  headers: { "Content-Type": "application/json" },
  withCredentials: true,
})

// Response interceptor: redirect to login on 401. On the login page a redirect
// would reload the page and remove the error message of a failed login.
api.interceptors.response.use(
  (response) => response,
  async (error) => {
    if (error.response?.status === 401 && window.location.pathname !== "/login") {
      window.location.href = "/login"
    }
    return Promise.reject(error)
  }
)

export default api
