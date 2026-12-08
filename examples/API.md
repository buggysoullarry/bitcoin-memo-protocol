# API examples

With the local regtest relay running, use PowerShell to publish the public vector and fetch it by transaction and output.

```powershell
$base = "http://127.0.0.1:8080"
$fixture = Get-Content -Raw testvectors/v1.json | ConvertFrom-Json
$record = $fixture.record
$body = $record | ConvertTo-Json -Compress

Invoke-RestMethod "$base/health"
Invoke-RestMethod "$base/v1/info"
Invoke-RestMethod "$base/v1/memos" -Method Post -ContentType "application/json" -Body $body
Invoke-RestMethod "$base/v1/memos/$($record.txid)"
Invoke-RestMethod "$base/v1/memos/$($record.txid)/$($record.vout)"

$query = @{ lookups = @(@{ txid = $record.txid; vout = $record.vout }) }
Invoke-RestMethod "$base/v1/memos/query" -Method Post -ContentType "application/json" -Body ($query | ConvertTo-Json -Depth 5)
```

Publication returns `{"id":"..."}` with HTTP 201 on initial acceptance or 200 on a live duplicate. A fetch returns `{"records":[{"id":"...","record":{...}}]}`. When more entries exist, use the returned `next` as the exclusive `after` query parameter or lookup field. A batch returns pages in request order. Errors use `{"error":"machine_readable_code"}`. The public vector has a synthetic outpoint and is accepted only when Core validation is off.
