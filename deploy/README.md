# OPEKEPE-HLF — Production Infrastructure (Plan 10)

## Αρχιτεκτονική

```
PUBLIC INTERNET
    │ HTTPS :443
    ▼
Oracle Cloud Free Tier VM  (10.99.0.1)
    ├── Nginx + Let's Encrypt → farmers.opekepe.gr
    ├── Σερβίρει farmer-portal/dist/
    ├── Proxy /api/* → 10.99.0.2:8090 (μέσω WireGuard)
    └── WireGuard peer (public, UDP 51820)
              │ WireGuard tunnel
              ▼
Laptop (10.99.0.2) — 26GB RAM / 8 cores
    └── 6 LXC containers (lxcbr0, 10.0.0.0/8)
        ├── lxc-opekepe    10.0.1.1  peer+orderer+CA+CouchDB+backend:8090
        ├── lxc-aade       10.0.2.1  peer+orderer+CA+CouchDB+backend:8091
        ├── lxc-regional   10.0.3.1  peer+orderer+CA+CouchDB+backend:8092
        ├── lxc-ministry   10.0.4.1  peer+orderer+CA+CouchDB+backend:8093
        ├── lxc-bank       10.0.5.1  peer+CA+CouchDB+backend:8094
        └── lxc-euobserver 10.0.6.1  peer+CA+CouchDB (read-only)
```

## Βήμα-βήμα setup

### Βήμα 1: LXC setup (laptop)
```bash
sudo apt-get install lxc lxc-templates bridge-utils
sudo ./lxc-setup/01-install-lxc.sh
# → REBOOT αν χρειάζεται cgroup v2
sudo ./lxc-setup/02-create-containers.sh
sudo ./lxc-setup/03-install-deps.sh
```

### Βήμα 2: WireGuard (laptop → Oracle VM)
```bash
# Στο laptop:
sudo ./wireguard/setup-laptop.sh
# Αντίγραψε το laptop public key

# Στο Oracle VM:
sudo ./wireguard/setup-oracle.sh <LAPTOP_PUBLIC_KEY>
# Αντίγραψε το Oracle public key πίσω

# Αποθήκευσε Oracle public key:
echo '<ORACLE_PUBLIC_KEY>' > ./wireguard/keys/oracle-public.key
# Επανεκκίνηση WireGuard:
sudo wg-quick down wg0 && sudo wg-quick up wg0
# Test:
sudo ./wireguard/test-connectivity.sh
```

### Βήμα 3: Μοίρασμα crypto materials
```bash
# Τρέξε πρώτα: network/scripts/crypto-config.sh (αν δεν έχει τρέξει)
sudo ./lib/distribute-crypto.sh
```

### Βήμα 4-5: Εκκίνηση network
```bash
# 26GB laptop:
sudo ./start-all.sh

# 15GB συνεργάτης (lite mode):
sudo ./start-all.sh --lite
```

### Βήμα 6: Fabric init (μία φορά)
```bash
sudo lxc-attach -n lxc-opekepe -- bash /opt/opekepe-hlf/deploy/opekepe/fabric-init.sh
```

### Βήμα 7: Oracle VM Nginx + SSL
```bash
# Στο Oracle VM:
sudo ./oracle-vm/setup-nginx-ssl.sh --domain farmers.opekepe.gr
# ή για demo χωρίς domain:
sudo ./oracle-vm/setup-nginx-ssl.sh --no-ssl

# Deploy farmer-portal (από laptop):
./oracle-vm/deploy-portal.sh <ORACLE_PUBLIC_IP>
```

## RAM εκτιμήσεις

| Profile | Per container | 6 containers | Υπόλοιπο |
|---------|--------------|--------------|-----------|
| FULL (26GB) | ~2.3GB | ~14GB | 12GB ελεύθερο |
| LITE (15GB) | ~1.0GB | ~6GB  | 9GB ελεύθερο |

**Για τον συνεργάτη (15GB):** `sudo ./start-all.sh --lite`  
ή: `export OPEKEPE_RAM_PROFILE=lite`

## Scripts

| Script | Τρέχει σε | Σκοπός |
|--------|-----------|--------|
| `lxc-setup/01-install-lxc.sh` | laptop (root) | Εγκατάσταση LXC |
| `lxc-setup/02-create-containers.sh` | laptop (root) | Δημιουργία 6 containers |
| `lxc-setup/03-install-deps.sh` | laptop (root) | Docker/Go/Node μέσα |
| `wireguard/setup-laptop.sh` | laptop (root) | WireGuard laptop peer |
| `wireguard/setup-oracle.sh` | Oracle VM (root) | WireGuard Oracle peer |
| `wireguard/test-connectivity.sh` | laptop | Connectivity test |
| `lib/distribute-crypto.sh` | laptop (root) | Crypto materials σε containers |
| `opekepe/start.sh` | lxc-opekepe | Εκκίνηση OPEKEPE services |
| `opekepe/fabric-init.sh` | lxc-opekepe | Channel + chaincode (1 φορά) |
| `oracle-vm/setup-nginx-ssl.sh` | Oracle VM (root) | Nginx + SSL |
| `oracle-vm/deploy-portal.sh` | laptop | Build + rsync farmer-portal |
| `start-all.sh` | laptop (root) | Εκκίνηση ΟΛΩ |
| `stop-all.sh` | laptop (root) | Διακοπή ΟΛΩ |

## Security

- Fabric gRPC (7051): **μόνο** μέσα στο lxcbr0 (10.0.0.0/8)
- Org portals (dapp): **μόνο** μέσα στο lxcbr0
- Backend REST (808x): μέσω WireGuard (10.99.0.0/24) — **ΟΧΙ public**
- Oracle VM open ports: 80, 443, 51820 (UDP) **ΜΟΝΟ**
- Farmer portal: public, HTTPS, Let's Encrypt

## Troubleshooting

```bash
# Container logs:
lxc-attach -n lxc-opekepe -- journalctl -u opekepe-backend -f

# Docker logs:
lxc-attach -n lxc-opekepe -- docker logs peer0.opekepe -f

# Nginx errors:
lxc-attach -n lxc-opekepe -- tail -f /var/log/opekepe/nginx-error.log

# WireGuard status:
sudo wg show wg0

# Peer health:
lxc-attach -n lxc-opekepe -- docker exec peer0.opekepe peer node status
```
