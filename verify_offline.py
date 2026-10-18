import platform
import sys

import google.protobuf
import grpc
from saleae import automation
from saleae.grpc import saleae_pb2


assert sys.version_info[:2] == (3, 11), sys.version
assert google.protobuf.__version__ == "3.20.3", google.protobuf.__version__
assert grpc.__version__ == "1.62.3", grpc.__version__
assert saleae_pb2.THIS_API_VERSION_MAJOR == 1
assert automation.Manager is not None

print(f"Python: {platform.python_version()}")
print(f"Architecture: {platform.machine()}")
print(f"grpcio: {grpc.__version__}")
print(f"protobuf: {google.protobuf.__version__}")
print("Saleae Automation API: OK")
