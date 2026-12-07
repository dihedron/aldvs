# tag::imports[]
import math
# end::imports[]

# tag::init[]
def hypot(a, b):
    return math.sqrt(a * a + b * b)
# end::init[]

print(hypot(3, 4))
