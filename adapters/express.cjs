// Requires Node 20+. The destination is fixed even for absolute-form URLs.
const http = require('node:http')
const allowed = ['user-agent', 'accept-language', 'sec-ch-ua', 'referer', 'authorization', 'x-api-key', 'cookie']

module.exports = function artexfight(port = 9091) {
  return (req, res, next) => {
    const headers = { 'x-af-peer': req.socket.remoteAddress }
    for (const name of allowed) if (req.headers[name]) headers[name] = req.headers[name]
    let completed = false
    function pass() {
      if (!completed) {
        completed = true
        next()
      }
    }
    try {
      const check = http.request({
        hostname: '127.0.0.1', port, headers, method: req.method,
        path: req.originalUrl, timeout: 33000
      }, reply => {
        if (completed) return reply.resume()
        if (reply.headers['set-cookie']) {
          res.append('Set-Cookie', reply.headers['set-cookie'])
          res.set('Cache-Control', 'private, no-store')
        }
        if (reply.statusCode === 204 || reply.statusCode >= 500) {
          reply.resume()
          return pass()
        }
        completed = true
        res.status(reply.statusCode)
        for (const name of ['content-type', 'cache-control', 'content-security-policy', 'retry-after', 'location', 'referrer-policy', 'x-content-type-options']) {
          if (reply.headers[name]) res.set(name, reply.headers[name])
        }
        reply.on('error', () => res.destroy()).pipe(res)
      })
      res.once('close', () => {
        completed = true
        check.destroy()
      })
      check.on('timeout', () => check.destroy(new Error('decision timeout')))
      check.on('error', pass)
      check.end()
    } catch { pass() }
  }
}
