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
      if(body !== '{"operation":"records"}\n') {
        const m=JSON.parse(body);
        const record=m.record;
        if(process.env.ACK_WRITES!=='enabled'||Object.keys(m).sort().join(',')!=='operation,record'||m.operation!=='create'||!record||Object.keys(record).sort().join(',')!=='row,table'||record.table!=='records'||!Array.isArray(record.row)||record.row.length!==2||!Number.isSafeInteger(record.row[0])||typeof record.row[1]!=='string'){socket.destroy();return;}
        // Commit before ACK; duplicate identities fail instead of replacing data.
        if(process.env.TEST_FALSE_ACK!=='enabled'){
          const db=new DatabaseSync(database);
          try{db.exec('PRAGMA busy_timeout=2000');db.prepare('INSERT INTO records(id,value) VALUES(?,?)').run(...record.row);}
          finally{db.close();}
        }
        socket.end(JSON.stringify({accepted:true,record})+'\n');return;
      }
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
