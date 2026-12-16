"""Private operator console for one local owner and a new tenant."""
from getpass import getpass
import json
import os
import subprocess
import sys

if not sys.stdin.isatty() or len(sys.argv) != 2:
    sys.exit("Run from a private terminal with the path to gomar-server.")
details = {
    "operator": input("Recovery administrator: "),
    "operatorPassword": getpass("Administrator password: "),
    "tenant": input("Legal business name: "),
    "cuit": input("CUIT: "),
    "outlet": input("First outlet: "),
    "email": input("Owner email: "),
    "password": getpass("New owner password: "),
}
with subprocess.Popen([sys.argv[1], "-state", os.environ["GOMAR_STATE"], "-admit-owner"],
                      text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as command:
    command.stdin.write(json.dumps(details) + "\n")
    command.stdin.flush()
    if command.stdout.readline().strip() != "Email submitted":
        sys.exit("Admission stopped before email confirmation.")
    command.stdin.write(getpass("Code from owner: ") + "\n")
    command.stdin.close()
    print(command.stdout.read().strip())
    sys.exit(command.wait())
