# Dreamhost

## Configuration

### Example

```json
{
  "settings": [
    {
      "provider": "dreamhost",
      "domain": "example.com",
      "host": "@",
      "key": "dhapi_0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
      "ip_version": "ipv4"
    }
  ]
}
```

### Compulsory parameters

- `"domain"` is the domain to update (for example, `example.com`).
- `"key"` is your DreamHost API v1 key (in `dhapi_<64 hex characters>` format).

### Optional parameters

- `"host"` is the subdomain/record name to update (defaults to `"@"` for the zone apex).
- `"ip_version"` can be `"ipv4"`, `"ipv6"`, or `"ipv4 or ipv6"` (defaults to `"ipv4 or ipv6"`).

## DreamHost API Setup

1. Open the [DreamHost Panel API Keys dashboard](https://panel.dreamhost.com/?tree=api.dashboard) and create a new API key (**legacy API keys are not compatible** with the DreamHost v1 API).
2. Grant the key both **`dns:read`** and **`dns:write`** permissions (read and write permissions are independent).
3. Ensure the target DNS record is not DreamHost-managed (`isProtected: true`, such as records managed by DreamHost hosting or email), as protected records cannot be modified via the API.
