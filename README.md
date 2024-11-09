# DOCSIS Toolkit

DOCSIS Toolkit is a comprehensive tool designed to interface with DOCSIS cable modems and CMTS, providing functionalities like PNM analysis, spectrum data handling, and more.

## Project Structure
- `cmd/`: Contains the main application entry point.
- `config/`: Handles configuration loading and management.
- `internal/`: Contains all backend code
- `internal/api`: Contains all the api router(the code that says what funmction handles the request ;) )
- `frontend/`: Contains the web-based frontend code.
- `Makefile`: Build and management commands for the project.

## Configuration
Edit `config.yaml` to customize settings such as:
- SNMP community strings
- Nameservers
- TFTP server details
- HTTP port and whether to serve the frontend

## TFTP Configuration
There are 3 diffrent methods for configuring how the docsis toolkit gets the PNM Files

### "http"
- docsis-toolkit connects to the external tftp sevrer via http and tries to download the generated file
### "local"
- docsis-toolkit looks in the folder `./pnm` for the data
### "internal" (recommended)
- This is the recommended method 
- docsis-toolkit is the tftp Server and listens for the requested files and rejects any other.
- there are no integrated wait timers -> as soon as the file is there go and do the parsing
- the TFTP-Server Adress needs to be set to where the modems will push the Data. This can also be a NAT IP.


## Building and Running
### Build
```bash
make build
