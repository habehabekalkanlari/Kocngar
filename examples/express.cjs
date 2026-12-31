const app = require('express')()
app.use(require('../adapters/express.cjs')())
app.use((req, res) => res.send('origin'))
app.listen(3000, '127.0.0.1')
