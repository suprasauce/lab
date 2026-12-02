"""Expected application errors, translated to JSON at the HTTP boundary."""
class ServiceError(Exception):
    def __init__(self, status_code, message):
        super().__init__(message)
        self.status_code = status_code
        self.message = message
