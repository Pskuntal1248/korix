// Trusted bounded line-JSON fixture, not a SQL endpoint or generic DB service.
const net = require('net');
const {DatabaseSync} = require('node:sqlite');
const database = process.env.TEST_DATABASE || '/data/records.sqlite';
net.createServer(socket => {
  socket.setTimeout(2000, () => socket.destroy());
  let body=''; let handled=false;
  socket.on('data', chunk => {
    if(handled) return;
    body += chunk.toString('utf8');
    if(Buffer.byteLength(body)>32768) {handled=true;socket.destroy();return;}
    if(!body.includes('\n')) return;
    handled=true;
    try {
      if(body !== '{"operation":"records"}\n') {socket.destroy();return;}
      const mode = process.env.RECORDS_MODE || 'ok';
      if(mode !== 'ok') {socket.end(JSON.stringify({error:'records unavailable'})+'\n');return;}
      const db = new DatabaseSync(database, {readOnly:true});
      let rows;
      try {rows=db.prepare('SELECT id,value FROM records ORDER BY id LIMIT 101').all().map(r=>[r.id,r.value]);}
      finally {db.close();}
      socket.end(JSON.stringify({records:rows})+'\n');
    } catch {socket.destroy();}
  });
  socket.on('error', () => {});
}).listen(Number(process.env.TEST_PORT || 8081), process.env.TEST_BIND || '0.0.0.0');
