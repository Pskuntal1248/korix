// Trusted dependency-free fixture: no package installation or external network.
const http = require('http');
let MODE='ok';
const records = require('./records.json');
http.createServer((req, res) => {
  if(req.method !== 'GET') {res.writeHead(405);res.end();return;}
  if(req.url === '/health') {res.writeHead(200);res.end('ready');return;}
  if(req.url === '/unrelated') {res.writeHead(200, {'Content-Type':'application/json'});res.end(JSON.stringify(records));return;}
  if(req.url === '/business') {res.writeHead(MODE === 'ok' ? 200 : 503);res.end(MODE === 'ok' ? 'business' : 'broken');return;}
  res.writeHead(404);res.end();
}).listen(Number(process.env.PORT || 8080), process.env.TEST_BIND || '0.0.0.0');
