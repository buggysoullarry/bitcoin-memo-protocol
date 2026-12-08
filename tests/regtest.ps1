$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$container = "bmp-regtest-$PID"
$fixture = Get-Content -Raw (Join-Path $PSScriptRoot '../testvectors/v1.json') | ConvertFrom-Json
Push-Location (Join-Path $PSScriptRoot '..')
try {
    docker run -d --rm --name $container -p 127.0.0.1::18443 bitcoin/bitcoin:29.0 '-regtest' '-txindex=1' '-rpcbind=0.0.0.0' '-rpcallowip=0.0.0.0/0' '-rpcuser=bmp' '-rpcpassword=bmp-local-test' | Out-Null
    $binding = docker port $container 18443/tcp
    $cli = @('exec', $container, 'bitcoin-cli', '-regtest', '-rpcuser=bmp', '-rpcpassword=bmp-local-test')
    $ready = $false
    for ($attempt = 0; $attempt -lt 30; $attempt++) {
        if ((docker logs $container 2>&1 | Out-String) -match 'Done loading') { $ready = $true; break }
        Start-Sleep -Seconds 1
    }
    if (!$ready) { throw 'Bitcoin Core did not become ready' }
    $blocks = docker @cli generatetoaddress 1 $fixture.address | ConvertFrom-Json -NoEnumerate
    $block = docker @cli getblock $blocks[0] | ConvertFrom-Json
    $env:BMP_TEST_RPC = "http://$binding"
    $env:BMP_TEST_TXID = $block.tx[0]
    go test -count=1 ./tests -run '^TestBitcoinCore$' -v
} finally {
    Remove-Item Env:BMP_TEST_RPC, Env:BMP_TEST_TXID -ErrorAction SilentlyContinue
    $PSNativeCommandUseErrorActionPreference = $false
    docker stop $container 2>$null | Out-Null
    Pop-Location
}
